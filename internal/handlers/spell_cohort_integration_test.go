//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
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
)

// cohortDice rolls the highest face up to face, so every roll is known.
type cohortDice struct {
	mu          sync.Mutex
	face, calls int
	// queue is a run of faces the next dice show, in order, before every die
	// shows face again.
	queue []int
}

func (d *cohortDice) Intn(n int) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.calls++
	if len(d.queue) > 0 {
		face := d.queue[0]
		d.queue = d.queue[1:]
		return min(face, n) - 1
	}
	return min(d.face, n) - 1
}

func TestIntegrationSpellCohort(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Spell cohort fixture", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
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
	var location uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Chapel','room') RETURNING id`, campaign).Scan(&location))

	// An isolated total level 11 Cleric: PB 4, Wisdom +3, 80 Hit Points.
	spells := []string{"sacred-flame", "spare-the-dying", "aid", "mass-healing-word", "detect-magic", "detect-evil-and-good", "detect-poison-and-disease", "gentle-repose", "locate-object", "magic-weapon", "warding-bond", "guidance", "mending", "resistance"}
	encode := func(value any) string {
		t.Helper()
		raw, err := json.Marshal(value)
		must(err)
		return string(raw)
	}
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
	ruling := func(distance int, cover string, willing bool) map[string]any {
		return map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{mira}, "location_id": location, "hidden": false, "distance_feet": distance, "line_of_sight": true, "cover": cover, "willing": willing}
	}
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, bram, encode(ruling(5, "none", true)))

	known := []uuid.UUID{}
	npc := func(name string, alive bool, hp int, properties map[string]any) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, campaign, name, hp, alive, location, encode(properties)).Scan(&id))
		known = append(known, id)
		return id
	}
	creature := func(name string, distance int, cover string) uuid.UUID {
		r := ruling(distance, cover, false)
		r["max_hp"], r["dexterity_save_modifier"] = 37, 1
		return npc(name, true, 37, map[string]any{"srd521_spell_target": r})
	}
	ghoul := creature("Ghoul", 60, "three-quarters")
	farGhoul := creature("Far ghoul", 61, "none")
	walled := creature("Walled ghoul", 10, "total")
	sense := func(name string, distance int, barrier, kind, subject string) uuid.UUID {
		return npc(name, true, 5, map[string]any{"srd521_sense": map[string]any{"profile": "sense-v1", "actor_ids": []uuid.UUID{mira}, "location_id": location, "hidden": false, "distance_feet": distance, "direction": "north", "barrier": barrier, "sense": kind, "kind": subject}})
	}
	sense("Imp", 29, "none", "creature-type", "fiend")
	sense("Villager", 5, "none", "creature-type", "humanoid")
	sense("Distant imp", 31, "none", "creature-type", "fiend")
	sense("Sealed imp", 10, "lead-thin-sheet", "creature-type", "fiend")
	sense("Vial", 12, "none", "poison", "wyvern venom")
	sense("Cough", 12, "none", "illness", "common cold")
	locate := func(name, kind string, seen bool, distance int, lead bool) uuid.UUID {
		return npc(name, true, 1, map[string]any{"srd521_locate": map[string]any{"profile": "locate-object-v1", "actor_ids": []uuid.UUID{mira}, "location_id": location, "kind": kind, "seen_within_30_feet": seen, "distance_feet": distance, "direction": "east", "moving": false, "heading": "", "lead_in_path": lead}})
	}
	chapelKey := locate("Chapel key", "key", true, 999, false)
	unseenKey := locate("Secret key", "key", false, 40, true)
	remains := npc("Fallen scout", false, 0, map[string]any{"srd521_remains": map[string]any{"profile": "remains-v1", "actor_ids": []uuid.UUID{mira}, "location_id": location, "hidden": false, "distance_feet": 5, "line_of_sight": true, "cover": "none"}})
	foe := npc("Practice foe", true, 30, map[string]any{"srd521_target": map[string]any{"profile": "unarmored-fixture-v1", "actor_id": bram.String(), "distance_feet": 5}})
	exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) VALUES($1,1,'Arrive','game_action','Known creatures.',$2)`, campaign, known)

	item := func(owner uuid.UUID, name, kind string, equipped bool, properties string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties) VALUES($1,$2,$3,$4,'common',$5,$6::jsonb) RETURNING id`, campaign, owner, name, kind, equipped, properties).Scan(&id))
		return id
	}
	sword := item(bram, "Longsword", "weapon", true, `{"srd521_id":"longsword","srd521_magical":false}`)
	item(bram, "Old blade", "weapon", false, `{"srd521_id":"longsword"}`)
	cloak := item(mira, "Torn cloak", "misc", false, `{"srd521_damage":{"profile":"mending-v1","damage":"tear","count":1,"dimensions_inches":[12,1,0]}}`)
	item(mira, "Long rip", "misc", false, `{"srd521_damage":{"profile":"mending-v1","damage":"tear","count":1,"dimensions_inches":[13.2,1,0]}}`)
	item(mira, "Twice torn", "misc", false, `{"srd521_damage":{"profile":"mending-v1","damage":"tear","count":2,"dimensions_inches":[2,1,0]}}`)
	pouch := item(mira, "Coin pouch", "misc", false, `{"srd521_gold":1,"srd521_cp":3}`)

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
	// refill restores the fixture's slots between sections.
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
	vitals := func(id uuid.UUID) string {
		return scalar(`SELECT hp||'/'||max_hp FROM player_characters WHERE id=$1`, id)
	}

	// Preview is inert; a bad selection, a stale revision and a failed history
	// write change nothing; racing and replayed confirmations apply once.
	before := campaignSnapshot(t, campaign)
	aid := request(spell("aid", 2), mira, bram)
	if campaignSnapshot(t, campaign) != before || dice.calls != 0 {
		t.Fatal("preview wrote or rolled")
	}
	for name, targets := range map[string][]uuid.UUID{"none": nil, "duplicate": {bram, bram}, "foreign": {uuid.New()}, "creature": {ghoul}, "four": {mira, bram, ghoul, foe}} {
		bad := aid
		bad.ActionID, bad.TargetIDs = uuid.New(), targets
		if _, err := newEngine().ConfirmAction(ctx, campaign, bad); !errors.Is(err, engine.ErrActionRefresh) {
			t.Fatalf("%s accepted: %v", name, err)
		}
	}
	for _, slot := range []int{1, 0, 7, 10} {
		if prepare(spell("aid", slot)).Available {
			t.Fatalf("Aid accepted slot %d", slot)
		}
	}
	restore := rejectHistory(t, "Aid (Magic action")
	_, failure := newEngine().ConfirmAction(ctx, campaign, aid)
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
			_, raced[i] = newEngine().ConfirmAction(ctx, campaign, aid)
		}(i)
	}
	wg.Wait()
	for _, err := range raced {
		if err != nil && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	first := confirm(aid)
	if !sameTurnResult(first, confirm(aid)) || vitals(mira) != "85/85" || vitals(bram) != "17/17" {
		t.Fatalf("Aid applied %s %s", vitals(mira), vitals(bram))
	}
	conflict := aid
	conflict.TargetIDs = []uuid.UUID{mira}
	if _, err := newEngine().ConfirmAction(ctx, campaign, conflict); !errors.Is(err, engine.ErrActionIDConflict) {
		t.Fatalf("conflicting payload: %v", err)
	}
	// A repeat cast heals nothing; a higher slot adds only the increase.
	exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, bram)
	cast("aid", 2, bram)
	if vitals(bram) != "10/17" {
		t.Fatalf("recast healed: %s", vitals(bram))
	}
	cast("aid", 3, bram)
	if vitals(bram) != "15/22" {
		t.Fatalf("upcast: %s", vitals(bram))
	}
	// Aid casts don't combine: a weaker one a minute later adds nothing while
	// the stronger applies, then applies on its own clock once it ends.
	_, _, _, err = db.AdvanceCampaignTime(ctx, testPool, campaign, 0, 1)
	must(err)
	if !slices.Contains(offered(prepare(spell("aid", 2))), bram) {
		t.Fatal("a weaker Aid was not offered")
	}
	if weaker := cast("aid", 2, bram); vitals(bram) != "15/22" || !strings.Contains(weaker.Results[0].Outcome, "stronger Aid already applies") {
		t.Fatalf("a weaker Aid combined: %s %+v", vitals(bram), weaker)
	}
	// Any clock writer ends Aid, removing only its own bonus.
	_, _, _, err = db.AdvanceCampaignTime(ctx, testPool, campaign, 7, 59)
	must(err)
	if vitals(bram) != "15/17" || vitals(mira) != "80/80" || scalar(`SELECT stats#>>'{srd521_aid,bonus}' FROM player_characters WHERE id=$1`, bram) != "5" || scalar(`SELECT stats#>>'{srd521_aid,suppressed}' FROM player_characters WHERE id=$1`, bram) != "" {
		t.Fatalf("the waiting Aid did not resume: %s %s", vitals(bram), vitals(mira))
	}
	_, _, _, err = db.AdvanceCampaignTime(ctx, testPool, campaign, 0, 1)
	must(err)
	if vitals(bram) != "12/12" || vitals(mira) != "80/80" || scalar(`SELECT stats->>'srd521_aid' FROM player_characters WHERE id=$1`, bram) != "" {
		t.Fatalf("Aid did not expire: %s %s", vitals(bram), vitals(mira))
	}
	exec(`UPDATE player_characters SET hp=12 WHERE id=$1`, bram)

	refill()
	// Sacred Flame: 60 feet and Total Cover; no cover bonus; disclosure.
	flame := prepare(spell("sacred-flame", 0))
	if got := offered(flame); !slices.Equal(got, []uuid.UUID{ghoul}) || slices.Contains(got, farGhoul) || slices.Contains(got, walled) {
		t.Fatalf("Sacred Flame targets: %+v", flame)
	}
	burned := cast("sacred-flame", 0, ghoul)
	// d20 3 + 1 fails DC 15; level 11 rolls three d8 of 3.
	if burned.Total != 9 || len(burned.Dice) != 3 || scalar(`SELECT hp::text FROM npcs WHERE id=$1`, ghoul) != "28" || strings.Contains(encode(burned), "hp_before") {
		t.Fatalf("Sacred Flame: %+v", burned)
	}

	// Warding Bond needs both worn 50 GP rings and another willing creature.
	if p := prepare(spell("warding-bond", 2)); p.Available || !strings.Contains(p.Reason, "platinum ring") {
		t.Fatalf("bond without rings: %+v", p)
	}
	item(mira, "Platinum ring", "misc", true, `{"srd521_id":"platinum-ring","value_gp":50}`)
	bramRing := item(bram, "Platinum ring", "misc", true, `{"srd521_id":"platinum-ring","value_gp":49}`)
	if prepare(spell("warding-bond", 2)).Available {
		t.Fatal("bond accepted a cheap ring")
	}
	exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','50') WHERE id=$1`, bramRing)
	if got := offered(prepare(spell("warding-bond", 2))); !slices.Equal(got, []uuid.UUID{bram}) {
		t.Fatalf("bond targets: %v", got)
	}
	cast("warding-bond", 2, bram)
	// Resistance (cantrip) on Bram: bludgeoning only.
	cast("resistance:bludgeoning", 0, bram)
	// A 20-foot fall rolls 2d6 of 3 = 6: Resistance takes 3, the bond halves
	// the remaining 3 to 1, and Mira takes that same 1.
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_fall}','{"id":"ledge","height_feet":20,"landing":"solid","flying":false,"onto_creature":false,"fall_prevention":false}') WHERE id=$1`, bram)
	fall := receiptAs[srd521.FallReceipt](t, confirm(request(game.ActionIntent{ActorID: bram, Kind: srd521.FallResolve, EntryID: "ledge"})))
	if fall.Damage != 1 || fall.Resistance == nil || fall.Resistance.Reduced == nil || fall.Resistance.Reduced.Die != 3 || !strings.Contains(fall.Resistance.Shared, "Mira takes the same 1 damage") || vitals(bram) != "11/12" || vitals(mira) != "79/80" {
		t.Fatalf("fall under bond: %+v %s %s", fall, vitals(bram), vitals(mira))
	}
	// A second instance of the same type in the same turn is not reduced; the
	// bond alone halves it.
	exec(`UPDATE player_characters SET stats=jsonb_set(stats-'srd521_conditions','{srd521_fall}','{"id":"stair","height_feet":20,"landing":"solid","flying":false,"onto_creature":false,"fall_prevention":false}') WHERE id=$1`, bram)
	again := receiptAs[srd521.FallReceipt](t, confirm(request(game.ActionIntent{ActorID: bram, Kind: srd521.FallResolve, EntryID: "stair"})))
	if again.Damage != 3 || again.Resistance.Reduced != nil || vitals(bram) != "8/12" || vitals(mira) != "76/80" {
		t.Fatalf("second fall in one turn: %+v %s %s", again, vitals(bram), vitals(mira))
	}
	exec(`UPDATE player_characters SET hp=11,stats=stats-'srd521_conditions' WHERE id=$1`, bram)
	// At 61 feet the bond protects nothing.
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, bram, encode(ruling(61, "none", true)))
	if preview := prepare(game.ActionIntent{ActorID: bram, Kind: srd521.SavingThrow, Ability: "wisdom"}); preview.Modifier == nil || strings.Contains(strings.Join(preview.Options, " "), "Warding Bond") {
		t.Fatalf("bond at 61 feet: %+v", preview)
	}
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, bram, encode(ruling(5, "none", true)))
	// A saving throw adds the bond's +1.
	save := request(game.ActionIntent{ActorID: bram, Kind: srd521.SavingThrow, Ability: "wisdom"}, bram)
	if preview := prepare(game.ActionIntent{ActorID: bram, Kind: srd521.SavingThrow, Ability: "wisdom"}); !strings.Contains(strings.Join(preview.Options, " "), "Warding Bond") {
		t.Fatalf("bond not previewed: %+v", preview)
	}
	if check := receiptAs[srd521.CheckReceipt](t, confirm(save)); check.Modifier.Value != 2 || check.Total != 5 {
		t.Fatalf("bonded save: %+v", check)
	}
	// Dismissing the bond costs no action, and an Incapacitated caster can't.
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}','{"incapacitated":true}') WHERE id=$1`, mira)
	if p := prepare(spell("warding-bond:end", 0)); p.Available || !strings.Contains(p.Reason, "Incapacitated") {
		t.Fatalf("Incapacitated dismissal: %+v", p)
	}
	exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, mira)
	if p := prepare(spell("warding-bond:end", 0)); !p.Available || len(p.Costs) != 0 {
		t.Fatalf("dismissal cost: %+v", p)
	}
	cast("warding-bond:end", 0, mira)
	if scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,warding_bond,target_id}' FROM player_characters WHERE id=$1`, mira) != "" {
		t.Fatal("bond not dismissed")
	}

	// Guidance: every Athletics check adds the d4; other skills and saves none.
	cast("guidance:athletics", 0, bram)
	athletics := game.ActionIntent{ActorID: bram, Kind: srd521.AbilityCheck, Ability: "strength", Skill: "athletics"}
	for range 2 {
		if check := receiptAs[srd521.CheckReceipt](t, confirm(request(athletics))); check.Guidance == nil || check.Guidance.Die != 3 {
			t.Fatalf("guided check: %+v", check)
		}
	}
	if check := receiptAs[srd521.CheckReceipt](t, confirm(request(game.ActionIntent{ActorID: bram, Kind: srd521.AbilityCheck, Ability: "wisdom", Skill: "perception"}))); check.Guidance != nil {
		t.Fatal("Guidance applied to another skill")
	}

	_, _, _, err = db.AdvanceCampaignTime(ctx, testPool, campaign, 0, 2)
	must(err)
	if check := receiptAs[srd521.CheckReceipt](t, confirm(request(athletics))); check.Guidance != nil {
		t.Fatal("expired Guidance applied")
	}
	cast("guidance:athletics", 0, bram)

	// Resistance offers neither Force nor Psychic, and an unwilling or
	// non-adjacent creature is not offered.
	for _, entry := range []string{"resistance:force", "resistance:psychic", "resistance", "guidance", "guidance:all"} {
		if prepare(spell(entry, 0)).Available {
			t.Fatalf("%s accepted", entry)
		}
	}
	for _, facts := range []map[string]any{ruling(5, "none", false), ruling(6, "none", true)} {
		exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, bram, encode(facts))
		if slices.Contains(offered(prepare(spell("guidance:athletics", 0))), bram) {
			t.Fatalf("guidance offered: %v", facts)
		}
	}
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, bram, encode(ruling(5, "none", true)))

	refill()
	// Magic Weapon: +2 with a level 3 slot on a nonmagical weapon only; it
	// takes no concentration and a recast replaces it.
	if got := offered(prepare(spell("magic-weapon", 2))); !slices.Equal(got, []uuid.UUID{sword}) {
		t.Fatalf("weapons: %v", got)
	}
	enchanted := cast("magic-weapon", 3, sword)
	if enchanted.After == nil || enchanted.After.Spell != "guidance" {
		t.Fatalf("Magic Weapon took concentration: %+v", enchanted.After)
	}
	attack := game.ActionIntent{ActorID: bram, Kind: srd521.MartialAttack, EntryID: sword.String()}
	if p := prepare(attack); p.Modifier == nil || p.Modifier.Value != 7 {
		t.Fatalf("attack preview: %+v", p)
	}
	hit := receiptAs[srd521.AttackReceipt](t, confirm(request(attack, foe)))
	if hit.Modifier.Value != 7 || hit.DamageModifier != 5 {
		t.Fatalf("magic attack: %+v", hit)
	}
	cast("magic-weapon", 2, sword)
	if p := prepare(attack); p.Modifier.Value != 6 {
		t.Fatalf("recast stacked: %+v", p.Modifier)
	}

	// Spare the Dying: 0 HP and not dead, 15 feet doubled twice at level 11.
	if len(prepare(spell("spare-the-dying", 0)).Targets) != 0 {
		t.Fatal("healthy creature offered")
	}
	exec(`UPDATE player_characters SET hp=0,stats=stats||'{"srd521_conditions":{"unconscious":true,"prone":true},"srd521_death_saves":{"failures":2}}'::jsonb WHERE id=$1`, bram)
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, bram, encode(ruling(61, "none", true)))
	if prepare(spell("spare-the-dying", 0)).Available {
		t.Fatal("61 feet accepted")
	}
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, bram, encode(ruling(60, "none", true)))
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_death_saves}','{"failures":3,"dead":true}') WHERE id=$1`, bram)
	if prepare(spell("spare-the-dying", 0)).Available {
		t.Fatal("a dead creature was offered")
	}
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_death_saves}','{"failures":2}') WHERE id=$1`, bram)
	cast("spare-the-dying", 0, bram)
	if got := scalar(`SELECT hp||' '||(stats->'srd521_death_saves')::text FROM player_characters WHERE id=$1`, bram); got != `0 {"stable": true}` {
		t.Fatalf("not stable: %s", got)
	}
	// Mass Healing Word: one roll for all; 0 HP wakes; creature HP is private.
	word := cast("mass-healing-word", 3, mira, bram, ghoul)
	if word.Total != 9 || len(word.Dice) != 2 || vitals(bram) != "9/12" || word.Results[2].HPAfter != nil || scalar(`SELECT hp::text FROM npcs WHERE id=$1`, ghoul) != "37" {
		t.Fatalf("Mass Healing Word: %+v %s", word, vitals(bram))
	}
	if got := scalar(`SELECT (stats->'srd521_death_saves')::text||' '||COALESCE(stats->'srd521_conditions'->>'unconscious','false') FROM player_characters WHERE id=$1`, bram); got != " false" && got != "" {
		t.Fatalf("still unconscious: %q", got)
	}

	refill()
	// Detect spells disclose only known, in-range, unblocked trusted facts.
	if p := prepare(spell("detect-evil-and-good", 1)); strings.Contains(encode(p), "Imp") {
		t.Fatalf("preview disclosed a finding: %+v", p)
	}
	evil := cast("detect-evil-and-good", 1, mira)
	if len(evil.Results) != 1 || evil.Results[0].Outcome != "fiend, 29 feet north" || evil.After == nil || evil.After.Spell != "detect-evil-and-good" {
		t.Fatalf("Detect Evil and Good: %+v", evil)
	}
	if again := cast("detect-evil-and-good:sense", 0, mira); again.SlotsAfter != again.SlotsBefore || len(again.Results) != 1 {
		t.Fatalf("sense: %+v", again)
	}
	poison := cast("detect-poison-and-disease:ritual", 0, mira)
	if poison.TimeAfter-poison.TimeBefore != 606 || poison.SlotsAfter != poison.SlotsBefore || len(poison.Results) != 1 || poison.Results[0].Outcome != "wyvern venom (poison), 12 feet north" {
		t.Fatalf("Ritual poison: %+v", poison)
	}
	if prepare(spell("detect-evil-and-good:ritual", 0)).Available || prepare(spell("detect-poison-and-disease:ritual", 1)).Available {
		t.Fatal("bad Ritual accepted")
	}

	refill()
	// Detect Magic: a class slot, or a Ritual without one; then study.
	exec(`UPDATE npcs SET properties=properties||$2::jsonb WHERE id=$1`, chapelKey, encode(map[string]any{"srd521_magic": map[string]any{"profile": "detect-magic-v1", "bearer": "object", "actor_ids": []uuid.UUID{mira}, "location_id": location, "hidden": false, "distance_feet": 10, "barrier": "none", "visible": true, "origin": "other", "school": ""}}))
	slotted := cast("detect-magic", 1, mira)
	if slotted.SlotsAfter != slotted.SlotsBefore-1 || !strings.Contains(slotted.Reason, "is sensed") {
		t.Fatalf("slot Detect Magic: %+v", slotted)
	}
	ritual := cast("detect-magic:ritual", 0, mira)
	if ritual.SlotsAfter != ritual.SlotsBefore || ritual.TimeAfter-ritual.TimeBefore != 606 || ritual.After.StartedAt != ritual.TimeAfter || !strings.Contains(ritual.Reason, "Magic action on each of 101 turns") {
		t.Fatalf("Ritual Detect Magic: %+v", ritual)
	}
	study := receiptAs[srd521.DetectMagicReceipt](t, confirm(request(game.ActionIntent{ActorID: mira, Kind: srd521.DetectMagicStudy})))
	if len(study.Auras) != 1 {
		t.Fatalf("study: %+v", study)
	}

	refill()
	// Locate Object: only seen objects can be named; lead and 1,001 feet block;
	// a search by kind names nothing and gives no distance.
	if got := offered(prepare(spell("locate-object:specific", 2))); !slices.Equal(got, []uuid.UUID{chapelKey}) {
		t.Fatalf("known objects: %v %v", got, unseenKey)
	}
	found := cast("locate-object:specific", 2, chapelKey)
	if found.Results[0].Outcome != "to the east, not moving" || strings.Contains(found.Reason, "999") {
		t.Fatalf("locate: %+v", found)
	}
	exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_locate,distance_feet}','1001') WHERE id=$1`, chapelKey)
	if lost := cast("locate-object:sense", 0, mira); lost.Results[0].Outcome != "nothing is sensed within 1,000 feet" {
		t.Fatalf("1001 feet: %+v", lost)
	}
	if nearest := cast("locate-object:nearest-key", 2, mira); nearest.Results[0].Outcome != "nothing is sensed within 1,000 feet" {
		t.Fatalf("blocked nearest: %+v", nearest)
	}
	exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_locate,lead_in_path}','false') WHERE id=$1`, unseenKey)
	if nearest := cast("locate-object:nearest-key", 2, mira); strings.Contains(nearest.Reason, "Secret") || nearest.Results[0].Target != "Nearest key" || nearest.Results[0].Outcome != "to the east, not moving" {
		t.Fatalf("nearest: %+v", nearest)
	}

	refill()
	// Gentle Repose consumes exactly 2 Copper Pieces and revives nothing.
	exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_cp}','1') WHERE id=$1`, pouch)
	if prepare(spell("gentle-repose", 2)).Available {
		t.Fatal("repose without copper")
	}
	exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_cp}','3') WHERE id=$1`, pouch)
	if got := offered(prepare(spell("gentle-repose:ritual", 0))); !slices.Equal(got, []uuid.UUID{remains}) {
		t.Fatalf("remains: %v", got)
	}
	cast("gentle-repose:ritual", 0, remains)
	if got := scalar(`SELECT (SELECT properties->>'srd521_cp' FROM items WHERE id=$1)||' '||n.alive::text||' '||jsonb_array_length(n.properties->'srd521_gentle_repose')::text FROM npcs n WHERE n.id=$2`, pouch, remains); got != "1 false 1" {
		t.Fatalf("repose: %s", got)
	}

	// Mending: one break or tear of at most a foot; one uninterrupted minute.
	if got := offered(prepare(spell("mending", 0))); !slices.Equal(got, []uuid.UUID{cloak}) {
		t.Fatalf("mendable: %v", got)
	}
	if mended := cast("mending", 0, cloak); mended.TimeAfter-mended.TimeBefore != 60 || scalar(`SELECT properties->>'srd521_damage' FROM items WHERE id=$1`, cloak) != "" {
		t.Fatalf("mending: %+v", mended)
	}
	// The fixture has no rest, and in an encounter only Sacred Flame (against
	// the other creature) and Mass Healing Word (self) can be cast.
	if prepare(game.ActionIntent{ActorID: mira, Kind: srd521.LongRest}).Available {
		t.Fatal("the cohort fixture rested")
	}
	refill()
	rival := creature("Rival", 5, "none")
	exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, rival, mira.String())
	exec(`UPDATE session_logs SET npcs_involved=array_append(npcs_involved,$2) WHERE campaign_id=$1 AND turn_number=1`, campaign, rival)
	confirm(request(game.ActionIntent{ActorID: mira, Kind: combat.EncounterStart}, rival))
	encounter, err := game.ReadEncounter(ctx, testPool, campaign)
	must(err)
	if !encounter.Active().Player {
		confirm(request(game.ActionIntent{ActorID: mira, Kind: combat.EncounterEndTurn}))
	}
	if p := prepare(spell("aid", 2)); p.Available || !strings.Contains(p.Reason, "outside encounters") {
		t.Fatalf("Aid in an encounter: %+v", p)
	}
	if got := offered(prepare(spell("sacred-flame", 0))); !slices.Equal(got, []uuid.UUID{rival}) {
		t.Fatalf("encounter Sacred Flame: %v", got)
	}
	cast("sacred-flame", 0, rival)
	if prepare(spell("sacred-flame", 0)).Available {
		if _, err := newEngine().ConfirmAction(ctx, campaign, request(spell("sacred-flame", 0), rival)); !errors.Is(err, engine.ErrActionRefresh) {
			t.Fatalf("a second action in one turn: %v", err)
		}
	}
	// The cantrip left the turn's one spell slot for the Bonus Action spell.
	cast("mass-healing-word", 3, mira)

	if scalar(`SELECT stats->'custom'->>'keep' FROM player_characters WHERE id=$1`, mira) != "7" {
		t.Fatal("unrelated stats lost")
	}
}
