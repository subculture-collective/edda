//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestIntegrationSpellLife(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Spell life fixture", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	must(err)
	campaign := dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := testPool.Exec(ctx, sql, args...)
		must(err)
	}
	scalar := func(sql string, args ...any) string {
		t.Helper()
		var v *string
		must(testPool.QueryRow(ctx, sql, args...).Scan(&v))
		if v == nil {
			return ""
		}
		return *v
	}
	encode := func(value any) string {
		t.Helper()
		raw, err := json.Marshal(value)
		must(err)
		return string(raw)
	}
	var location uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Crypt','room') RETURNING id`, campaign).Scan(&location))

	// An isolated total level 11 Cleric: PB 4, Wisdom +3, 80 Hit Points.
	spells := []string{"sacred-flame", "aid", "gentle-repose", "cure-wounds", "revivify", "aura-of-life", "death-ward", "mass-cure-wounds", "greater-restoration"}
	clericStats := []byte(`{"srd521":{"class":"cleric","abilities":{"strength":10,"dexterity":12,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["insight","religion"],"armor":"none","hit_dice":11,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"cleric-spell-cohort-isolated-v1","isolated_entitlement":true,"spells":` + encode(spells) + `,"slots":[4,3,3,3,2,1,0,0,0]}}},"custom":{"keep":7}}`)
	fighterStats, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	must(err)
	character := func(name string, stats []byte, level, hp, xp int) uuid.UUID {
		t.Helper()
		pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: name, Stats: stats, Hp: int32(hp), MaxHp: int32(hp), Experience: int32(xp), Level: int32(level), Status: "active", Abilities: []byte(`[]`)})
		must(err)
		id := dbutil.FromPgtype(pc.ID)
		exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, id, location)
		return id
	}
	bram := character("Bram", fighterStats, 1, 12, 0)
	mira := character("Mira", clericStats, 11, 80, 85000)
	ruling := func(distance int, cover string) map[string]any {
		return map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{mira}, "location_id": location, "hidden": false, "distance_feet": distance, "line_of_sight": true, "cover": cover, "willing": true}
	}
	place := func(id uuid.UUID, facts map[string]any) {
		t.Helper()
		exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, id, encode(facts))
	}
	place(bram, ruling(5, "none"))

	npc := func(name string, alive bool, hp int, properties map[string]any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, campaign, name, hp, alive, location, encode(properties)).Scan(&id))
		exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1,COALESCE(max(turn_number),0)+1,'Arrive','game_action','Known creature.',ARRAY[$2]::uuid[] FROM session_logs WHERE campaign_id=$1`, campaign, id)
		return id
	}
	creature := func(name string, hp, distance int) uuid.UUID {
		r := ruling(distance, "none")
		r["max_hp"], r["dexterity_save_modifier"] = 37, 1
		return npc(name, true, hp, map[string]any{"srd521_spell_target": r})
	}
	ghoul := creature("Ghoul", 20, 5)
	farGhoul := creature("Far ghoul", 20, 6)
	item := func(owner uuid.UUID, name string, quantity int, properties string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,$3,'misc','common',$4,$5::jsonb) RETURNING id`, campaign, owner, name, quantity, properties).Scan(&id))
		return id
	}
	item(mira, "Coin pouch", 1, `{"srd521_gold":1,"srd521_cp":9}`)

	dice := &cohortDice{face: 3}
	newEngine := func() *engine.Engine {
		e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
		must(err)
		return e
	}
	prepare := func(intent game.ActionIntent) *game.ActionPreview {
		t.Helper()
		campaignRow, p, err := game.ReadActionSnapshot(ctx, testPool, campaign, intent.ActorID, testUserID, false)
		must(err)
		a, err := game.PrepareStoredAction(ctx, testPool, campaignRow, p, intent, false)
		must(err)
		return a.Preview
	}
	spell := func(entry string, slot int) game.ActionIntent {
		return game.ActionIntent{ActorID: mira, Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot}
	}
	request := func(intent game.ActionIntent, targets ...uuid.UUID) engine.PreparedAction {
		t.Helper()
		p := prepare(intent)
		if !p.Available {
			t.Fatalf("%s unavailable: %s", intent.EntryID+intent.Kind, p.Reason)
		}
		r := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
		if p.MaxTargets > 1 {
			r.TargetIDs = targets
		} else if len(targets) == 1 {
			r.TargetID = targets[0]
		}
		return r
	}
	confirm := func(r engine.PreparedAction) *engine.TurnResult {
		t.Helper()
		v, err := newEngine().ConfirmAction(ctx, campaign, r)
		must(err)
		return v
	}
	cast := func(entry string, slot int, targets ...uuid.UUID) srd521.CohortCastReceipt {
		t.Helper()
		return receiptAs[srd521.CohortCastReceipt](t, confirm(request(spell(entry, slot), targets...)))
	}
	refused := func(r engine.PreparedAction) {
		t.Helper()
		if _, err := newEngine().ConfirmAction(ctx, campaign, r); !errors.Is(err, engine.ErrActionRefresh) {
			t.Fatalf("accepted: %v", err)
		}
	}
	refill := func() {
		t.Helper()
		exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,slots}','[4,3,3,3,2,1,0,0,0]') WHERE id=$1`, mira)
	}
	offered := func(p *game.ActionPreview) []uuid.UUID {
		out := []uuid.UUID{}
		for _, target := range p.Targets {
			out = append(out, target.ID)
		}
		return out
	}
	same := func(got, want []uuid.UUID) bool {
		sorted := func(ids []uuid.UUID) []string {
			out := []string{}
			for _, id := range ids {
				out = append(out, id.String())
			}
			slices.Sort(out)
			return out
		}
		return slices.Equal(sorted(got), sorted(want))
	}
	vitals := func(id uuid.UUID) string {
		return scalar(`SELECT hp||'/'||max_hp FROM player_characters WHERE id=$1`, id)
	}
	state := func(id uuid.UUID, hp int) {
		t.Helper()
		exec(`UPDATE player_characters SET hp=$2,stats=stats-'srd521_conditions'-'srd521_death_saves'-'srd521_death' WHERE id=$1`, id, hp)
	}
	clock := func() int {
		t.Helper()
		now, err := game.ReadSpellClock(ctx, testPool, campaign)
		must(err)
		return now
	}
	advance := func(hours, minutes int) {
		t.Helper()
		_, _, _, err := db.AdvanceCampaignTime(ctx, testPool, campaign, hours, minutes)
		must(err)
	}
	// fall drops Bram: 1d6 per 10 feet, each showing 3.
	fall := func(feet int) srd521.FallReceipt {
		t.Helper()
		exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_fall}',$2::jsonb) WHERE id=$1`, bram, encode(map[string]any{"id": uuid.NewString(), "height_feet": feet, "landing": "solid", "flying": false, "onto_creature": false, "fall_prevention": false}))
		id := scalar(`SELECT stats#>>'{srd521_fall,id}' FROM player_characters WHERE id=$1`, bram)
		return receiptAs[srd521.FallReceipt](t, confirm(request(game.ActionIntent{ActorID: bram, Kind: srd521.FallResolve, EntryID: id})))
	}
	inTx := func(run func(pgx.Tx) error) error {
		tx, err := testPool.Begin(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(ctx) }()
		if err := run(tx); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	reduce := func(actor uuid.UUID, id string, amount int) (*srd521.HPMaxReductionReceipt, error) {
		var out *srd521.HPMaxReductionReceipt
		err := inTx(func(tx pgx.Tx) (err error) {
			out, err = engine.ReduceHitPointMaximum(ctx, tx, campaign, actor, nil, srd521.HPMaxReduction{ID: id, Source: "srd-5.2.1:monsters/fixture-drain", Amount: amount})
			return err
		})
		return out, err
	}

	// Cure Wounds: touch only, 2d8 per slot level + Wisdom, capped.
	state(bram, 1)
	if got := offered(prepare(spell("cure-wounds", 1))); !same(got, []uuid.UUID{mira, bram, ghoul}) || slices.Contains(got, farGhoul) {
		t.Fatalf("Cure Wounds targets: %v", got)
	}
	place(bram, ruling(6, "none"))
	if slices.Contains(offered(prepare(spell("cure-wounds", 1))), bram) {
		t.Fatal("6 feet is not touch")
	}
	place(bram, ruling(5, "none"))
	for _, slot := range []int{0, 7, 10} {
		if prepare(spell("cure-wounds", slot)).Available {
			t.Fatalf("Cure Wounds accepted slot %d", slot)
		}
	}
	before, rolls := campaignSnapshot(t, campaign), dice.calls
	cure := request(spell("cure-wounds", 1), bram)
	if campaignSnapshot(t, campaign) != before || dice.calls != rolls {
		t.Fatal("preview wrote or rolled")
	}
	bad := cure
	bad.TargetID = farGhoul
	refused(bad)
	if healed := receiptAs[srd521.CohortCastReceipt](t, confirm(cure)); healed.Total != 9 || len(healed.Dice) != 2 || vitals(bram) != "10/12" {
		t.Fatalf("Cure Wounds: %+v %s", healed, vitals(bram))
	}
	if healed := cast("cure-wounds", 2, bram); len(healed.Dice) != 4 || healed.Total != 15 || vitals(bram) != "12/12" {
		t.Fatalf("upcast Cure Wounds: %+v %s", healed, vitals(bram))
	}
	private := cast("cure-wounds", 1, ghoul)
	if private.Results[0].HPAfter != nil || private.Results[0].Outcome != "regains up to 9 Hit Points" || scalar(`SELECT hp::text FROM npcs WHERE id=$1`, ghoul) != "29" {
		t.Fatalf("creature healing: %+v", private)
	}

	// Mass Cure Wounds: a ruled point decides who can be chosen; a
	// recipient's own range and visibility do not.
	refill()
	if p := prepare(spell("mass-cure-wounds", 5)); p.Available || !strings.Contains(p.Reason, "ruled point") {
		t.Fatalf("no point: %+v", p)
	}
	listed := []uuid.UUID{mira, bram, ghoul, farGhoul}
	for _, name := range []string{"Wight", "Zombie", "Skeleton"} {
		listed = append(listed, creature(name, 10, 200))
	}
	unlisted := creature("Outside", 10, 5)
	point := func(change func(map[string]any)) {
		t.Helper()
		facts := map[string]any{"profile": "sphere-point-v1", "location_id": location, "hidden": false, "distance_feet": 60, "line_of_sight": true, "creature_ids": listed}
		if change != nil {
			change(facts)
		}
		exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_point}',$2::jsonb) WHERE id=$1`, mira, encode(facts))
	}
	for name, change := range map[string]func(map[string]any){
		"61 feet": func(f map[string]any) { f["distance_feet"] = 61 },
		"unseen":  func(f map[string]any) { f["line_of_sight"] = false },
		"hidden":  func(f map[string]any) { f["hidden"] = true },
		"foreign": func(f map[string]any) { f["location_id"] = uuid.New() },
		"extra":   func(f map[string]any) { f["radius_feet"] = 60 },
	} {
		point(change)
		if prepare(spell("mass-cure-wounds", 5)).Available {
			t.Fatalf("%s point accepted", name)
		}
	}
	point(nil)
	outOfSight := ruling(200, "total")
	outOfSight["line_of_sight"] = false
	place(bram, outOfSight)
	if got := offered(prepare(spell("mass-cure-wounds", 5))); !same(got, listed) || slices.Contains(got, unlisted) {
		t.Fatalf("Mass Cure Wounds targets: %v want %v", got, listed)
	}
	if prepare(spell("mass-cure-wounds", 4)).Available {
		t.Fatal("level 4 slot accepted")
	}
	mass := request(spell("mass-cure-wounds", 5), listed[:6]...)
	for _, targets := range [][]uuid.UUID{listed, {unlisted}, {bram, bram}, nil} {
		bad := mass
		bad.ActionID, bad.TargetIDs = uuid.New(), targets
		refused(bad)
	}
	state(bram, 0)
	exec(`UPDATE player_characters SET stats=stats||'{"srd521_conditions":{"unconscious":true,"prone":true}}'::jsonb WHERE id=$1`, bram)
	mass = request(spell("mass-cure-wounds", 5), mira, bram, ghoul)
	wave := receiptAs[srd521.CohortCastReceipt](t, confirm(mass))
	if wave.Total != 18 || len(wave.Dice) != 5 || len(wave.Results) != 3 || wave.Results[2].HPAfter != nil || vitals(bram) != "12/12" || scalar(`SELECT stats->'srd521_conditions'->>'unconscious' FROM player_characters WHERE id=$1`, bram) != "" {
		t.Fatalf("Mass Cure Wounds: %+v %s", wave, vitals(bram))
	}
	if prepare(spell("mass-cure-wounds", 6)).Available {
		t.Fatal("the used point healed again")
	}
	point(nil)
	if upcast := cast("mass-cure-wounds", 6, bram); len(upcast.Dice) != 6 || upcast.Total != 21 {
		t.Fatalf("upcast Mass Cure Wounds: %+v", upcast)
	}
	place(bram, ruling(5, "none"))

	// Revivify: a death Edda resolved is recorded with its time and cause.
	refill()
	state(bram, 12)
	killed := fall(100)
	if killed.ZeroHP == nil || !killed.ZeroHP.After.Dead {
		t.Fatalf("massive damage: %+v", killed)
	}
	if got := scalar(`SELECT (stats->'srd521_death')::text FROM player_characters WHERE id=$1`, bram); !strings.Contains(got, `"cause": "massive-damage"`) {
		t.Fatalf("death record: %s", got)
	}
	for _, entry := range []string{"cure-wounds", "death-ward"} {
		slot := 4
		if slices.Contains(offered(prepare(spell(entry, slot))), bram) {
			t.Fatalf("%s offered a dead character", entry)
		}
	}
	if p := prepare(spell("revivify", 3)); p.Available || !strings.Contains(p.Reason, "diamond") {
		t.Fatalf("no diamond: %+v", p)
	}
	diamond := item(mira, "Diamond", 2, `{"srd521_id":"diamond","value_gp":299}`)
	if prepare(spell("revivify", 3)).Available {
		t.Fatal("a 299 GP diamond accepted")
	}
	exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','300') WHERE id=$1`, diamond)
	if got := offered(prepare(spell("revivify", 3))); !same(got, []uuid.UUID{bram}) {
		t.Fatalf("Revivify targets: %v", got)
	}
	for _, slot := range []int{2, 7} {
		if prepare(spell("revivify", slot)).Available {
			t.Fatalf("Revivify accepted slot %d", slot)
		}
	}
	record := scalar(`SELECT (stats->'srd521_death')::text FROM player_characters WHERE id=$1`, bram)
	now := clock()
	death := func(value string) {
		t.Helper()
		exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_death}',$2::jsonb) WHERE id=$1`, bram, value)
	}
	for name, value := range map[string]any{
		"old age": srd521.NewDeathRecord(now, srd521.DeathByOldAge),
		"unknown": srd521.NewDeathRecord(now, "mystery"),
		"61 s":    srd521.NewDeathRecord(now-61, srd521.DeathBySaves),
		"future":  srd521.NewDeathRecord(now+1, srd521.DeathBySaves),
		"partial": map[string]any{"profile": "death-v1"},
		"null":    nil,
	} {
		death(encode(value))
		if prepare(spell("revivify", 3)).Available {
			t.Fatalf("%s death accepted", name)
		}
	}
	exec(`UPDATE player_characters SET stats=stats-'srd521_death' WHERE id=$1`, bram)
	if prepare(spell("revivify", 3)).Available {
		t.Fatal("a death of unknown time accepted")
	}
	death(encode(srd521.NewDeathRecord(now-60, srd521.DeathBySaves)))
	if !prepare(spell("revivify", 3)).Available {
		t.Fatal("60 seconds refused")
	}
	death(record)
	place(bram, ruling(6, "none"))
	if prepare(spell("revivify", 3)).Available {
		t.Fatal("6 feet is not touch")
	}
	place(bram, ruling(5, "none"))
	revive := request(spell("revivify", 3), bram)
	stale := revive
	advance(0, 2)
	stale.ActionID = uuid.New()
	refused(stale)
	if prepare(spell("revivify", 3)).Available {
		t.Fatal("two minutes later accepted")
	}
	death(encode(srd521.NewDeathRecord(clock(), srd521.DeathByMassiveDamage)))
	revive = request(spell("revivify", 3), bram)
	before = campaignSnapshot(t, campaign)
	restore := rejectHistory(t, "Revivify (Magic action")
	_, failure := newEngine().ConfirmAction(ctx, campaign, revive)
	restore()
	if failure == nil || campaignSnapshot(t, campaign) != before {
		t.Fatalf("history failure partially committed: %v", failure)
	}
	var wg sync.WaitGroup
	raced := make([]error, 2)
	for i := range raced {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, raced[i] = newEngine().ConfirmAction(ctx, campaign, revive)
		}(i)
	}
	wg.Wait()
	for _, err := range raced {
		if err != nil && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	revived := confirm(revive)
	if !sameTurnResult(revived, confirm(revive)) || vitals(bram) != "1/12" || scalar(`SELECT quantity::text FROM items WHERE id=$1`, diamond) != "1" {
		t.Fatalf("Revivify: %s %s", vitals(bram), scalar(`SELECT quantity::text FROM items WHERE id=$1`, diamond))
	}
	if got := scalar(`SELECT concat_ws(' ',stats->>'srd521_death',stats->>'srd521_death_saves',stats->'srd521_conditions'->>'unconscious',stats->'srd521_conditions'->>'prone') FROM player_characters WHERE id=$1`, bram); got != "true" {
		t.Fatalf("revived state: %q", got)
	}

	// #2063: the sixth Exhaustion level kills the character in the same
	// transaction, and Revivify returns it with one level fewer.
	heat := func(i int) srd521.ExhaustionLevel {
		return srd521.ExhaustionLevel{ID: fmt.Sprintf("heat-%d", i), Source: "srd-5.2.1:content/test/heat"}
	}
	tx, err := testPool.Begin(ctx)
	must(err)
	for i := range 6 {
		r, err := engine.GainExhaustion(ctx, tx, campaign, bram, nil, heat(i), clock())
		must(err)
		if r.After != i+1 || r.Died != (i == 5) {
			t.Fatalf("gain %d: %+v", i, r)
		}
	}
	if r, err := engine.GainExhaustion(ctx, tx, campaign, bram, nil, heat(5), clock()); err == nil && !r.Replay {
		t.Fatal("a replayed gain was not a replay")
	}
	if _, err := engine.GainExhaustion(ctx, tx, campaign, bram, nil, heat(6), clock()); err == nil {
		t.Fatal("a seventh level was added")
	}
	must(tx.Commit(ctx))
	if got := scalar(`SELECT concat_ws(' ',hp,stats#>>'{srd521_death_saves,dead}',stats#>>'{srd521_death,cause}') FROM player_characters WHERE id=$1`, bram); got != "0 true exhaustion" {
		t.Fatalf("death by Exhaustion: %q", got)
	}
	exec(`UPDATE items SET quantity=quantity+1 WHERE id=$1`, diamond)
	refill()
	back := cast("revivify", 3, bram)
	if got := scalar(`SELECT jsonb_array_length(stats#>'{srd521_exhaustion,levels}')::text FROM player_characters WHERE id=$1`, bram); got != "5" || vitals(bram) != "1/12" || !strings.Contains(back.Results[0].Outcome, "Exhaustion level 5") {
		t.Fatalf("revived from Exhaustion: %s %+v", got, back)
	}
	exec(`UPDATE player_characters SET stats=stats-'srd521_exhaustion' WHERE id=$1`, bram)

	// Gentle Repose stops the revival deadline. Creature deaths are recorded
	// by the damage that causes them.
	refill()
	scout, guard := creature("Scout", 1, 5), creature("Guard", 1, 5)
	for _, dead := range []uuid.UUID{scout, guard} {
		cast("sacred-flame", 0, dead)
		if got := scalar(`SELECT alive::text||' '||(properties->'srd521_death'->>'cause') FROM npcs WHERE id=$1`, dead); got != "false damage" {
			t.Fatalf("creature death: %s", got)
		}
		exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_remains',$2::jsonb) WHERE id=$1`, dead, encode(map[string]any{"profile": "remains-v1", "actor_ids": []uuid.UUID{mira}, "location_id": location, "hidden": false, "distance_feet": 5, "line_of_sight": true, "cover": "none"}))
	}
	if got := offered(prepare(spell("revivify", 3))); !same(got, []uuid.UUID{scout, guard}) {
		t.Fatalf("fresh remains: %v", got)
	}
	cast("gentle-repose", 2, scout)
	advance(24, 0)
	if got := offered(prepare(spell("revivify", 3))); !same(got, []uuid.UUID{scout}) {
		t.Fatalf("reposed remains a day later: %v", got)
	}
	cast("revivify", 3, scout)
	if got := scalar(`SELECT alive::text||' '||hp::text||' '||(properties ?| array['srd521_death','srd521_gentle_repose','srd521_remains'])::text FROM npcs WHERE id=$1`, scout); got != "true 1 false" {
		t.Fatalf("revived creature: %s", got)
	}
	if scalar(`SELECT quantity::text FROM items WHERE id=$1`, diamond) != "0" || prepare(spell("revivify", 3)).Available {
		t.Fatal("the second diamond was not consumed")
	}

	// Death Ward: the first drop to 0 leaves 1 HP and ends it.
	refill()
	state(bram, 5)
	warded := func() bool {
		return scalar(`SELECT stats->>'srd521_death_ward' FROM player_characters WHERE id=$1`, bram) != ""
	}
	cast("death-ward", 4, bram)
	first := fall(20)
	if first.ZeroHP == nil || first.ZeroHP.Event != srd521.ZeroHPDeathWard || first.HPAfter != 1 || vitals(bram) != "1/12" || warded() {
		t.Fatalf("Death Ward: %+v %s", first, vitals(bram))
	}
	if second := fall(20); second.ZeroHP == nil || second.ZeroHP.Event != srd521.ZeroHPDropped || vitals(bram) != "0/12" {
		t.Fatalf("a spent ward protected again: %+v", second)
	}
	state(bram, 12)
	cast("death-ward", 4, bram)
	if massive := fall(100); massive.ZeroHP == nil || massive.ZeroHP.Event != srd521.ZeroHPDeathWard || vitals(bram) != "1/12" || scalar(`SELECT stats->>'srd521_death' FROM player_characters WHERE id=$1`, bram) != "" {
		t.Fatalf("massive damage under a ward: %+v", massive)
	}
	refill()
	state(bram, 5)
	cast("death-ward", 4, bram)
	advance(8, 0)
	if expired := fall(20); expired.ZeroHP == nil || expired.ZeroHP.Event != srd521.ZeroHPDropped || vitals(bram) != "0/12" {
		t.Fatalf("expired ward: %+v", expired)
	}
	// An instant death without damage is negated once, even by two effects at
	// the same moment.
	state(bram, 12)
	cast("death-ward", 4, bram)
	negations := make([]*srd521.ZeroHPReceipt, 2)
	for i := range negations {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			raced[i] = inTx(func(tx pgx.Tx) (err error) {
				negations[i], err = engine.NegateInstantDeath(ctx, tx, campaign, bram, nil, "srd-5.2.1:spells/power-word-kill")
				return err
			})
		}(i)
	}
	wg.Wait()
	must(errors.Join(raced...))
	if (negations[0] == nil) == (negations[1] == nil) || warded() || vitals(bram) != "12/12" {
		t.Fatalf("instant death negations: %+v %s", negations, vitals(bram))
	}
	must(inTx(func(tx pgx.Tx) error {
		if _, err := engine.NegateInstantDeath(ctx, tx, campaign, bram, nil, "client"); err == nil {
			return errors.New("an untrusted source was accepted")
		}
		if _, err := engine.NegateInstantDeath(ctx, tx, uuid.New(), bram, nil, "srd-5.2.1:spells/power-word-kill"); !errors.Is(err, engine.ErrLifeEffectActor) {
			return errors.New("a foreign campaign was accepted")
		}
		return nil
	}))

	// Maximum Hit Point reductions lower the saved maximum and cap current
	// Hit Points; the sheet still projects.
	firstDrain, secondDrain := uuid.New(), uuid.New()
	for _, drain := range []struct {
		id     uuid.UUID
		amount int
		vitals string
	}{{firstDrain, 5, "7/7"}, {secondDrain, 3, "4/4"}} {
		got, err := reduce(bram, drain.id.String(), drain.amount)
		must(err)
		if got.Prevented || vitals(bram) != drain.vitals {
			t.Fatalf("reduction: %+v %s", got, vitals(bram))
		}
	}
	for name, bad := range map[string]struct {
		id     string
		amount int
	}{"duplicate": {firstDrain.String(), 1}, "not a UUID": {"drain", 1}, "nothing": {uuid.NewString(), 0}} {
		if _, err := reduce(bram, bad.id, bad.amount); err == nil {
			t.Fatalf("%s reduction accepted", name)
		}
	}
	// One that leaves no maximum kills. The transaction is rolled back, so Bram lives on.
	undo := errors.New("rolled back")
	if err := inTx(func(tx pgx.Tx) error {
		got, err := engine.ReduceHitPointMaximum(ctx, tx, campaign, bram, nil, srd521.HPMaxReduction{ID: uuid.NewString(), Source: "srd-5.2.1:monsters/fixture-drain", Amount: 4})
		if err != nil {
			return err
		}
		var maximum int
		var dead bool
		if err := tx.QueryRow(ctx, `SELECT max_hp,COALESCE((stats#>>'{srd521_death_saves,dead}')::bool,false) FROM player_characters WHERE id=$1`, bram).Scan(&maximum, &dead); err != nil {
			return err
		}
		if got.MaxHPAfter != 0 || maximum != 0 || !dead {
			return fmt.Errorf("no maximum left: %+v, %d, dead %t", got, maximum, dead)
		}
		return undo
	}); !errors.Is(err, undo) || vitals(bram) != "4/4" {
		t.Fatalf("a reduction to 0: %v %s", err, vitals(bram))
	}
	if !prepare(game.ActionIntent{ActorID: bram, Kind: srd521.SavingThrow, Ability: "wisdom"}).Available {
		t.Fatal("a reduced sheet does not project")
	}

	// Greater Restoration ends exactly one chosen reduction and heals nothing.
	refill()
	if p := prepare(spell("greater-restoration:hit-point-maximum", 5)); p.Available || !strings.Contains(p.Reason, "diamond dust") {
		t.Fatalf("no dust: %+v", p)
	}
	dust := item(mira, "Diamond dust", 1, `{"srd521_id":"diamond-dust","value_gp":99}`)
	if prepare(spell("greater-restoration:hit-point-maximum", 5)).Available {
		t.Fatal("99 GP of dust accepted")
	}
	exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','100') WHERE id=$1`, dust)
	for _, entry := range []string{"greater-restoration", "greater-restoration:curse", "greater-restoration:exhaustion"} {
		if prepare(spell(entry, 5)).Available {
			t.Fatalf("%s accepted", entry)
		}
	}
	if got := offered(prepare(spell("greater-restoration:hit-point-maximum", 5))); !same(got, []uuid.UUID{firstDrain, secondDrain}) {
		t.Fatalf("reductions: %v", got)
	}
	if prepare(spell("greater-restoration:hit-point-maximum", 4)).Available {
		t.Fatal("level 4 slot accepted")
	}
	restoration := request(spell("greater-restoration:hit-point-maximum", 5), firstDrain)
	bad = restoration
	bad.TargetID = bram
	refused(bad)
	restored := confirm(restoration)
	if !sameTurnResult(restored, confirm(restoration)) || vitals(bram) != "4/9" || scalar(`SELECT jsonb_array_length(stats->'srd521_hp_max_reductions')::text FROM player_characters WHERE id=$1`, bram) != "1" || scalar(`SELECT quantity::text FROM items WHERE id=$1`, dust) != "0" {
		t.Fatalf("Greater Restoration: %s", vitals(bram))
	}
	exec(`UPDATE items SET quantity=1 WHERE id=$1`, dust)
	cast("greater-restoration:hit-point-maximum", 5, secondDrain)
	if vitals(bram) != "4/12" || scalar(`SELECT stats->>'srd521_hp_max_reductions' FROM player_characters WHERE id=$1`, bram) != "" {
		t.Fatalf("last reduction: %s", vitals(bram))
	}
	// Greater Restoration ends Charmed from every source and nothing else.
	refill()
	exec(`UPDATE items SET quantity=1 WHERE id=$1`, dust)
	if prepare(spell("greater-restoration:charmed", 5)).Available {
		t.Fatal("nobody is Charmed")
	}
	instance := func(id, condition, creator string) srd521.ConditionInstance {
		return srd521.ConditionInstance{ID: id, Condition: condition, Source: "srd-5.2.1:content/spells/fixture-charm", Creator: creator}
	}
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, bram, encode(srd521.Conditions{Prone: true, Incapacitated: true, Instances: []srd521.ConditionInstance{instance("a", srd521.ConditionCharmed, ghoul.String()), instance("b", srd521.ConditionCharmed, farGhoul.String()), instance("c", srd521.ConditionPoisoned, "")}}))
	if got := offered(prepare(spell("greater-restoration:charmed", 5))); !same(got, []uuid.UUID{bram}) {
		t.Fatalf("Charmed targets: %v", got)
	}
	if prepare(spell("greater-restoration:petrified", 5)).Available {
		t.Fatal("nobody is Petrified")
	}
	freed := cast("greater-restoration:charmed", 5, bram)
	left, err := srd521.DecodeConditions([]byte(scalar(`SELECT stats::text FROM player_characters WHERE id=$1`, bram)))
	must(err)
	if left.Has(srd521.ConditionCharmed) || !left.Has(srd521.ConditionPoisoned) || !left.Prone || !left.Incapacitated || !strings.Contains(freed.Reason, "no longer Charmed") || strings.Contains(encode(freed), ghoul.String()) {
		t.Fatalf("after Greater Restoration: %+v %+v", left, freed)
	}
	// #624: Petrified ends; Hit Points and the other conditions stay.
	refill()
	exec(`UPDATE items SET quantity=1 WHERE id=$1`, dust)
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, bram, encode(srd521.Conditions{Incapacitated: true, Instances: []srd521.ConditionInstance{srd521.FleshToStonePetrified("stone")}}))
	hpBefore := vitals(bram)
	unstone := cast("greater-restoration:petrified", 5, bram)
	left, err = srd521.DecodeConditions([]byte(scalar(`SELECT stats::text FROM player_characters WHERE id=$1`, bram)))
	must(err)
	if left.Has(srd521.ConditionPetrified) || !left.Incapacitated || vitals(bram) != hpBefore || !strings.Contains(unstone.Results[0].Outcome, "no longer Petrified") {
		t.Fatalf("Petrified: %+v %+v", left, unstone)
	}
	// #623: one Exhaustion level, never all of them.
	refill()
	exec(`UPDATE items SET quantity=1 WHERE id=$1`, dust)
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_exhaustion}',$2::jsonb) WHERE id=$1`, bram, encode(srd521.Exhaustion{Levels: []srd521.ExhaustionLevel{heat(1), heat(2)}}))
	if got := offered(prepare(spell("greater-restoration:exhaustion", 5))); !same(got, []uuid.UUID{bram}) {
		t.Fatalf("Exhaustion targets: %v", got)
	}
	rested := cast("greater-restoration:exhaustion", 5, bram)
	if got := scalar(`SELECT jsonb_array_length(stats#>'{srd521_exhaustion,levels}')::text FROM player_characters WHERE id=$1`, bram); got != "1" || !strings.Contains(rested.Results[0].Outcome, "2 to 1") {
		t.Fatalf("Greater Restoration Exhaustion: %s %+v", got, rested)
	}
	exec(`UPDATE player_characters SET stats=stats-'srd521_exhaustion' WHERE id=$1`, bram)
	state(bram, 4)
	exec(`UPDATE player_characters SET hp=12 WHERE id=$1`, bram)

	// A reduction and Aid keep their own parts of the maximum.
	refill()
	state(bram, 12)
	cast("aid", 2, bram)
	aided := uuid.NewString()
	_, err = reduce(bram, aided, 11)
	must(err)
	advance(8, 1)
	if vitals(bram) != "1/1" || !prepare(game.ActionIntent{ActorID: bram, Kind: srd521.SavingThrow, Ability: "wisdom"}).Available {
		t.Fatalf("Aid ending under a reduction: %s", vitals(bram))
	}
	exec(`UPDATE player_characters SET hp=12,max_hp=12,stats=stats-'srd521_hp_max_reductions' WHERE id=$1`, bram)

	// Aura of Life: membership is read live; Necrotic damage is halved and
	// Hit Point maximums hold inside it.
	refill()
	state(mira, 80)
	state(bram, 12)
	aura := cast("aura-of-life", 4, mira)
	if aura.After == nil || aura.After.Spell != "aura-of-life" || aura.After.ExpiresAt-aura.After.StartedAt != 600 {
		t.Fatalf("Aura of Life: %+v", aura)
	}
	saveAgainst := func(damageType string) srd521.SaveDamageReceipt {
		t.Helper()
		state(bram, 12)
		id := uuid.NewString()
		exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_save_damage}',$2::jsonb) WHERE id=$1`, bram, encode(map[string]any{"id": id, "ability": "wisdom", "dc": 14, "dc_known": true, "on_success": "half", "damage_type": damageType, "dice_count": 2, "die_sides": 6}))
		return receiptAs[srd521.SaveDamageReceipt](t, confirm(request(game.ActionIntent{ActorID: bram, Kind: srd521.SaveDamageResolve, EntryID: id})))
	}
	for _, trial := range []struct {
		facts      map[string]any
		damageType string
		damage     int
	}{{ruling(30, "none"), "necrotic", 3}, {ruling(30, "none"), "fire", 6}, {ruling(31, "none"), "necrotic", 6}, {ruling(5, "total"), "necrotic", 6}} {
		place(bram, trial.facts)
		if got := saveAgainst(trial.damageType); got.Damage != trial.damage {
			t.Fatalf("%v %s in the aura: %+v", trial.facts["distance_feet"], trial.damageType, got)
		}
	}
	place(bram, ruling(30, "none"))
	state(bram, 12)
	for _, actor := range []uuid.UUID{bram, mira} {
		held, err := reduce(actor, uuid.NewString(), 5)
		must(err)
		if !held.Prevented || held.MaxHPAfter != held.MaxHPBefore {
			t.Fatalf("maximum fell in the aura: %+v", held)
		}
	}
	// An ally starting its turn at 0 HP regains 1; outside, it rolls a save.
	dying := func(saves string) {
		t.Helper()
		state(bram, 0)
		exec(`UPDATE player_characters SET stats=stats||jsonb_build_object('srd521_conditions','{"unconscious":true,"prone":true}'::jsonb,'srd521_death_saves',$2::jsonb) WHERE id=$1`, bram, saves)
	}
	deathSave := func() srd521.ZeroHPReceipt {
		t.Helper()
		return receiptAs[srd521.ZeroHPReceipt](t, confirm(request(game.ActionIntent{ActorID: bram, Kind: srd521.DeathSave})))
	}
	for _, saves := range []string{`{"failures":2}`, `{"stable":true}`} {
		dying(saves)
		if p := prepare(game.ActionIntent{ActorID: bram, Kind: srd521.DeathSave}); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Aura of Life") {
			t.Fatalf("aura not previewed: %+v", p)
		}
		started := clock()
		got := deathSave()
		if got.Event != srd521.ZeroHPAuraOfLife || got.HPAfter != 1 || got.Die != 0 || vitals(bram) != "1/12" || clock()-started != 6 {
			t.Fatalf("aura start of turn: %+v %s", got, vitals(bram))
		}
		if prepare(game.ActionIntent{ActorID: bram, Kind: srd521.DeathSave}).Available {
			t.Fatal("a second tick was offered")
		}
	}
	// An older build's 0 HP without Unconscious is repaired first, in or out of
	// an aura.
	state(bram, 0)
	if p := prepare(game.ActionIntent{ActorID: bram, Kind: srd521.DeathSave}); !p.Available || strings.Contains(strings.Join(p.Options, " "), "Aura of Life") {
		t.Fatalf("repair preview promised healing: %+v", p)
	}
	place(bram, ruling(31, "none"))
	dying(`{"failures":1}`)
	if got := deathSave(); got.Event != srd521.ZeroHPDeathSave || vitals(bram) != "0/12" {
		t.Fatalf("outside the aura: %+v", got)
	}
	place(bram, ruling(30, "none"))
	// The caster's own aura grants itself no start-of-turn healing, and an
	// aura ends with its concentration.
	if own, err := game.ReadAuraOfLife(ctx, testPool, campaign, mira, clock(), true); err != nil || own != nil {
		t.Fatalf("self start-of-turn: %+v %v", own, err)
	}
	advance(0, 11)
	state(bram, 12)
	if got := saveAgainst("necrotic"); got.Damage != 6 {
		t.Fatalf("expired aura: %+v", got)
	}
	state(bram, 12)
	if got, err := reduce(bram, uuid.NewString(), 2); err != nil || got.Prevented || vitals(bram) != "10/10" {
		t.Fatalf("expired aura held the maximum: %+v %v", got, err)
	}
	exec(`UPDATE player_characters SET hp=12,max_hp=12,stats=stats-'srd521_hp_max_reductions' WHERE id=$1`, bram)

	// In an encounter Cure Wounds reaches the caster, and the other creature
	// only within touch of the current distance.
	refill()
	rival := creature("Rival", 20, 5)
	exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, rival, mira.String())
	confirm(request(game.ActionIntent{ActorID: mira, Kind: combat.EncounterStart}, rival))
	encounter, err := game.ReadEncounter(ctx, testPool, campaign)
	must(err)
	if !encounter.Active().Player {
		confirm(request(game.ActionIntent{ActorID: mira, Kind: combat.EncounterEndTurn}))
	}
	for entry, slot := range map[string]int{"death-ward": 4, "aura-of-life": 4} {
		if p := prepare(spell(entry, slot)); p.Available || !strings.Contains(p.Reason, "outside encounters") {
			t.Fatalf("%s in an encounter: %+v", entry, p)
		}
	}
	if got := offered(prepare(spell("cure-wounds", 1))); !same(got, []uuid.UUID{mira, rival}) {
		t.Fatalf("encounter Cure Wounds: %v", got)
	}
	cast("cure-wounds", 1, rival)
	if scalar(`SELECT hp::text FROM npcs WHERE id=$1`, rival) != "29" {
		t.Fatalf("encounter healing: %s", scalar(`SELECT hp::text FROM npcs WHERE id=$1`, rival))
	}

	// A real turn start: an ally knocked to 0 HP regains 1 when its next turn
	// begins, and rolls no Death Saving Throw.
	confirm(request(game.ActionIntent{ActorID: mira, Kind: combat.EncounterEndTurn}))
	exec(`UPDATE npcs SET hp=1 WHERE id=$1`, rival)
	cast("sacred-flame", 0, rival)
	refill()
	cast("aura-of-life", 4, mira)
	state(bram, 1)
	var sword uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties) VALUES($1,$2,'Longsword','weapon','common',true,'{"srd521_id":"longsword"}') RETURNING id`, campaign, bram).Scan(&sword))
	foe := creature("Practice foe", 30, 5)
	exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, foe, bram.String())
	dice.face = 20
	started := confirm(request(game.ActionIntent{ActorID: bram, Kind: combat.EncounterStart, EntryID: sword.String()}, foe))
	encounter, err = game.ReadEncounter(ctx, testPool, campaign)
	must(err)
	turn := started
	if encounter.Active().Player && vitals(bram) == "1/12" {
		turn = confirm(request(game.ActionIntent{ActorID: bram, Kind: combat.EncounterEndTurn}))
	}
	var payload struct {
		DeathSave *srd521.ZeroHPReceipt `json:"death_save"`
	}
	must(json.Unmarshal(turn.AppliedToolCalls[0].Result, &payload))
	if payload.DeathSave == nil || payload.DeathSave.Event != srd521.ZeroHPAuraOfLife || vitals(bram) != "1/12" || !strings.Contains(turn.Narrative, "drops to 0 HP") && !strings.Contains(turn.Narrative, "Dropped to 0 HP") {
		t.Fatalf("encounter turn start in the aura: %+v %s %q", payload.DeathSave, vitals(bram), turn.Narrative)
	}

	if scalar(`SELECT stats->'custom'->>'keep' FROM player_characters WHERE id=$1`, mira) != "7" {
		t.Fatal("unrelated stats lost")
	}
}
