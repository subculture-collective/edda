//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// campaignSnapshot is every row a rejected or rolled-back action must leave alone.
func campaignSnapshot(t *testing.T, campaign uuid.UUID) string {
	t.Helper()
	var value string
	if err := testPool.QueryRow(context.Background(), `SELECT jsonb_build_object(
 'actors',(SELECT jsonb_agg(to_jsonb(p) ORDER BY id) FROM player_characters p WHERE campaign_id=$1),
 'creatures',(SELECT jsonb_agg(to_jsonb(n) ORDER BY id) FROM npcs n WHERE campaign_id=$1),
 'items',(SELECT jsonb_agg(to_jsonb(i) ORDER BY id) FROM items i WHERE campaign_id=$1),
 'clock',(SELECT jsonb_agg(to_jsonb(c)) FROM campaign_time c WHERE campaign_id=$1),
 'casts',(SELECT jsonb_agg(to_jsonb(c) ORDER BY id) FROM concentration_casts c WHERE campaign_id=$1),
 'links',(SELECT jsonb_agg(to_jsonb(r) ORDER BY cast_id,recipient_id) FROM concentration_recipients r WHERE cast_id IN (SELECT id FROM concentration_casts WHERE campaign_id=$1)),
 'emanation_saves',(SELECT jsonb_agg(to_jsonb(s) ORDER BY s.cast_id,s.creature_id,s.encounter_id,s.turn_sequence) FROM emanation_saves s JOIN concentration_casts c ON c.id=s.cast_id WHERE c.campaign_id=$1),
 'history',(SELECT jsonb_agg(to_jsonb(l) ORDER BY id) FROM session_logs l WHERE campaign_id=$1),
 'receipts',(SELECT jsonb_agg(to_jsonb(a) ORDER BY id) FROM turn_attempts a WHERE campaign_id=$1))::text`, campaign).Scan(&value); err != nil {
		t.Fatal(err)
	}
	return value
}

// rejectHistory makes the next history write containing marker fail, and
// returns the function that removes the trigger.
func rejectHistory(t *testing.T, marker string) func() {
	t.Helper()
	ctx := context.Background()
	if _, err := testPool.Exec(ctx, `CREATE FUNCTION reject_marked_history() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF position('`+marker+`' in NEW.llm_response) > 0 THEN RAISE EXCEPTION 'history failure'; END IF; RETURN NEW; END; $$; CREATE TRIGGER reject_marked_history BEFORE INSERT ON session_logs FOR EACH ROW EXECUTE FUNCTION reject_marked_history()`); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if _, err := testPool.Exec(ctx, `DROP TRIGGER reject_marked_history ON session_logs; DROP FUNCTION reject_marked_history()`); err != nil {
			t.Fatal(err)
		}
	}
}

// receiptAs decodes the first applied tool call's receipt.
func receiptAs[T any](t *testing.T, result *engine.TurnResult) T {
	t.Helper()
	var payload struct {
		Receipt T `json:"receipt"`
	}
	if err := json.Unmarshal(result.AppliedToolCalls[0].Result, &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Receipt
}

func TestIntegrationBlessRecipients(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Bless fixture", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	must(err)
	campaign := dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := testPool.Exec(ctx, sql, args...)
		must(err)
	}
	var location uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Chapel','room') RETURNING id`, campaign).Scan(&location))

	cleric, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	must(err)
	clericStats, err := cleric.Stats()
	must(err)
	fighterStats, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	must(err)
	character := func(name string, stats []byte, hp int) uuid.UUID {
		t.Helper()
		pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: name, Stats: stats, Hp: int32(hp), MaxHp: int32(hp), Level: 1, Status: "active", Abilities: []byte(`[]`)})
		must(err)
		id := dbutil.FromPgtype(pc.ID)
		exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, id, location)
		return id
	}
	mira, iona, bram := character("Mira", clericStats, 10), character("Iona", clericStats, 10), character("Bram", fighterStats, 12)
	// Deliberate test entitlement, never inferred from the recorded preparation.
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,isolated_bless}','true')||'{"custom":{"keep":7}}'::jsonb WHERE id=ANY($1)`, []uuid.UUID{mira, iona})
	casters := []uuid.UUID{mira, iona}
	facts := func(distance int, cover string, hidden bool) map[string]any {
		return map[string]any{"profile": "bless-isolated-v1", "actor_ids": casters, "location_id": location, "hidden": hidden, "distance_feet": distance, "line_of_sight": true, "cover": cover}
	}
	encode := func(value any) string {
		t.Helper()
		raw, err := json.Marshal(value)
		must(err)
		return string(raw)
	}
	for _, id := range []uuid.UUID{bram, iona} {
		exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_bless}',$2::jsonb) WHERE id=$1`, id, encode(facts(30, "half", false)))
	}
	var known []uuid.UUID
	creature := func(name string, ruling map[string]any, met bool) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,$2,37,true,$3,jsonb_build_object('srd521_bless',$4::jsonb)) RETURNING id`, campaign, name, location, encode(ruling)).Scan(&id))
		if met {
			known = append(known, id)
		}
		return id
	}
	guard := creature("Known guard", facts(5, "none", false), true)
	hidden := creature("Hidden lurker", facts(5, "none", true), true)
	unmet := creature("Unmet stranger", facts(5, "none", false), false)
	far := creature("Far sentry", facts(35, "none", false), true)
	covered := creature("Walled monk", facts(10, "total", false), true)
	// The Fighter's encounter foe is also a creature Bless may name.
	foe := creature("Practice foe", facts(5, "none", false), true)
	exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, foe, bram.String())
	exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) VALUES($1,1,'Arrive','game_action','Known creatures.',$2)`, campaign, known)
	var weapon, symbol uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties) VALUES($1,$2,'Longsword','weapon','common',true,'{"srd521_id":"longsword"}') RETURNING id`, campaign, bram).Scan(&weapon))
	must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties) VALUES($1,$2,'Holy Symbol','misc','common',false,'{}') RETURNING id`, campaign, mira).Scan(&symbol))
	exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties) VALUES($1,$2,'Holy Symbol','misc','common',false,'{"srd521_id":"holy-symbol","value_gp":5}')`, campaign, iona)

	dice := &lifecycleIntegrationDice{}
	newEngine := func() *engine.Engine {
		e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
		must(err)
		return e
	}
	prepare := func(intent game.ActionIntent) *game.ActionPreview {
		t.Helper()
		c, p, err := game.ReadActionSnapshot(ctx, testPool, campaign, intent.ActorID, testUserID, false)
		must(err)
		a, err := game.PrepareStoredAction(ctx, testPool, c, p, intent, false)
		must(err)
		return a.Preview
	}
	blessIntent := func(actor uuid.UUID) game.ActionIntent {
		return game.ActionIntent{ActorID: actor, Kind: srd521.SpellCast, EntryID: srd521.BlessSpell, SlotLevel: 1}
	}
	request := func(intent game.ActionIntent, target uuid.UUID, recipients ...uuid.UUID) engine.PreparedAction {
		t.Helper()
		p := prepare(intent)
		if !p.Available {
			t.Fatalf("unavailable: %+v", p)
		}
		return engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: target, TargetIDs: recipients}
	}
	confirm := func(r engine.PreparedAction) *engine.TurnResult {
		t.Helper()
		v, err := newEngine().ConfirmAction(ctx, campaign, r)
		must(err)
		return v
	}
	effect := func(recipient uuid.UUID) uuid.UUID {
		t.Helper()
		now, err := game.ReadSpellClock(ctx, testPool, campaign)
		must(err)
		e, err := game.ReadBlessEffect(ctx, testPool, campaign, recipient, now)
		must(err)
		if e == nil {
			return uuid.Nil
		}
		return e.ID
	}

	// The Material component is explicit: a focus ruling, an unkeyed item, a
	// cheaper price and a text price are refused.
	for _, properties := range []string{`{}`, `{"srd521_id":"holy-symbol","value_gp":4}`, `{"srd521_id":"holy-symbol","value_gp":"5"}`, `{"srd521_id":"holy-symbol","value_gp":5.5}`} {
		exec(`UPDATE items SET properties=$2::jsonb WHERE id=$1`, symbol, properties)
		if p := prepare(blessIntent(mira)); p.Available || !strings.Contains(p.Reason, "Holy Symbol") {
			t.Fatalf("component accepted: %s %+v", properties, p)
		}
	}
	// Without a price of its own a Holy Symbol has the listed one, 5 GP.
	exec(`UPDATE items SET properties='{"srd521_id":"holy-symbol"}' WHERE id=$1`, symbol)
	if p := prepare(blessIntent(mira)); !p.Available {
		t.Fatalf("listed price refused: %+v", p)
	}
	exec(`UPDATE items SET properties='{"srd521_item":"srd-5.2.1:content/items/holy-symbol/variant/amulet"}' WHERE id=$1`, symbol)
	if p := prepare(blessIntent(mira)); !p.Available {
		t.Fatalf("a bought Holy Symbol refused: %+v", p)
	}
	exec(`UPDATE items SET properties='{"srd521_id":"holy-symbol","value_gp":5}' WHERE id=$1`, symbol)

	// Only known, visible, in-range creatures are listed; no private statistics.
	preview := prepare(blessIntent(mira))
	offered := []uuid.UUID{}
	for _, target := range preview.Targets {
		offered = append(offered, target.ID)
	}
	want := []uuid.UUID{mira, iona, bram, guard, foe}
	if !preview.Available || len(offered) != len(want) {
		t.Fatalf("preview: %+v", preview)
	}
	for _, id := range want {
		if !slices.Contains(offered, id) {
			t.Fatalf("missing recipient %s in %+v", id, preview.Targets)
		}
	}
	if raw := encode(preview); strings.Contains(raw, `"hp"`) || strings.Contains(raw, "Hidden") || strings.Contains(raw, "Unmet") || strings.Contains(raw, "Far sentry") || strings.Contains(raw, "Walled") {
		t.Fatalf("preview disclosed: %s", raw)
	}

	// The TUI adapter prepares through the same engine path. The current
	// character, Bram, cannot cast Bless, so the refusal names one who can; the
	// TUI's /as picks either entitled caster.
	if current, err := newEngine().PreviewBless(ctx, campaign); err != nil || current.Available || current.Intent.ActorID != bram || !strings.HasSuffix(current.Reason, "/as Iona /bless") {
		t.Fatalf("current character: %+v %v", current, err)
	}
	for _, caster := range []uuid.UUID{mira, iona} {
		// The recipient rulings name Mira, so only her list is complete.
		if named, err := newEngine().PreviewBless(engine.WithActor(ctx, caster), campaign); err != nil || !named.Available || named.Intent.ActorID != caster || (caster == mira && len(named.Targets) != len(want)) || dice.calls != 0 {
			t.Fatalf("TUI preparation disconnected: %+v %v", named, err)
		}
	}

	// The authorized HTTP adapter refuses forged costs, dice and timing.
	logger := log.New(io.Discard)
	ah := &handlers.ActionHandlers{Engine: newEngine(), Queries: q, Logger: logger}
	owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
	router := chi.NewRouter()
	router.Use(auth.NewNoOpMiddleware(testUserID).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		campaignRoutes := owner.CampaignRoutes(r)
		campaignRoutes.Post("/action/confirm", handlers.AnyRulesWrite, ah.ConfirmAction)
	})
	post := func(body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/campaigns/"+campaign.String()+"/action/confirm", strings.NewReader(body)))
		return rec
	}
	for _, field := range []string{`"costs":[]`, `"dice":[4]`, `"expires_at":999999`} {
		if rec := post(`{"action_id":"` + uuid.NewString() + `","expected_revision":"forged","intent":{"actor_id":"` + mira.String() + `","kind":"spell-cast"},` + field + `}`); rec.Code != http.StatusBadRequest {
			t.Fatalf("forged field accepted: %s %d", field, rec.Code)
		}
	}

	// Every bad selection rejects the whole cast before any write.
	good := request(blessIntent(mira), uuid.Nil, mira, bram, guard)
	before := campaignSnapshot(t, campaign)
	var otherCampaignCreature = uuid.New()
	for name, recipients := range map[string][]uuid.UUID{
		"none": nil, "duplicate": {mira, bram, bram}, "fourth": {mira, bram, guard, iona},
		"foreign": {mira, otherCampaignCreature}, "hidden": {mira, hidden}, "unmet": {mira, unmet},
		"out of range": {mira, far}, "total cover": {mira, covered}, "nil": {uuid.Nil},
	} {
		bad := good
		bad.ActionID, bad.TargetIDs = uuid.New(), recipients
		if _, err := newEngine().ConfirmAction(ctx, campaign, bad); !errors.Is(err, engine.ErrActionRefresh) {
			t.Fatalf("%s accepted: %v", name, err)
		}
	}
	single := good
	single.ActionID, single.TargetID = uuid.New(), mira
	if _, err := newEngine().ConfirmAction(ctx, campaign, single); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("single and multiple targets accepted: %v", err)
	}
	if campaignSnapshot(t, campaign) != before || dice.calls != 0 {
		t.Fatal("rejected selection wrote or rolled")
	}
	// A recipient or component change after the preview makes it stale.
	exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_bless,distance_feet}','31') WHERE id=$1`, guard)
	if _, err := newEngine().ConfirmAction(ctx, campaign, good); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale recipient accepted: %v", err)
	}
	exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_bless,distance_feet}','5') WHERE id=$1`, guard)
	stale := request(blessIntent(mira), uuid.Nil, mira, bram, guard)
	exec(`UPDATE items SET properties='{"srd521_id":"holy-symbol","value_gp":4}' WHERE id=$1`, symbol)
	if _, err := newEngine().ConfirmAction(ctx, campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale component accepted: %v", err)
	}
	exec(`UPDATE items SET properties='{"srd521_id":"holy-symbol","value_gp":5}' WHERE id=$1`, symbol)

	// A failed history write rolls the slot, cast and every link back.
	first := request(blessIntent(mira), uuid.Nil, mira, bram, guard)
	before = campaignSnapshot(t, campaign)
	restore := rejectHistory(t, "Bless on Mira")
	_, failure := newEngine().ConfirmAction(ctx, campaign, first)
	restore()
	if failure == nil || campaignSnapshot(t, campaign) != before {
		t.Fatalf("history failure partially committed: %v", failure)
	}
	// Racing confirmations of the same request commit it once.
	var wg sync.WaitGroup
	results := make([]*engine.TurnResult, 2)
	raced := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			results[i], raced[i] = newEngine().ConfirmAction(ctx, campaign, first)
		}(i)
	}
	wg.Wait()
	for _, err := range raced {
		if err != nil && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	cast := confirm(first)
	for i := range results {
		if results[i] != nil && !sameTurnResult(cast, results[i]) {
			t.Fatal("replay changed the receipt")
		}
	}
	var casts, links, slots int
	must(testPool.QueryRow(ctx, `SELECT count(*) FROM concentration_casts WHERE campaign_id=$1 AND spell='bless'`, campaign).Scan(&casts))
	must(testPool.QueryRow(ctx, `SELECT count(*) FROM concentration_recipients WHERE cast_id=$1`, first.ActionID).Scan(&links))
	must(testPool.QueryRow(ctx, `SELECT (stats#>>'{srd521,casting,slots}')::int FROM player_characters WHERE id=$1`, mira).Scan(&slots))
	if casts != 1 || links != 3 || slots != 1 || dice.calls != 0 {
		t.Fatalf("casts=%d links=%d slots=%d calls=%d", casts, links, slots, dice.calls)
	}
	changed := first
	changed.TargetIDs = []uuid.UUID{mira}
	if _, err := newEngine().ConfirmAction(ctx, campaign, changed); !errors.Is(err, engine.ErrActionIDConflict) {
		t.Fatalf("conflicting payload accepted: %v", err)
	}
	if raw := encode(cast); strings.Contains(raw, `"hp":37`) {
		t.Fatalf("receipt disclosed creature HP: %s", raw)
	}
	// One identity owns every link, and each recipient reloads it.
	for _, recipient := range []uuid.UUID{mira, bram, guard} {
		if effect(recipient) != first.ActionID {
			t.Fatalf("recipient %s lost its effect", recipient)
		}
	}
	if effect(iona) != uuid.Nil || effect(foe) != uuid.Nil {
		t.Fatal("unselected creature blessed")
	}

	// A recipient's saving throw adds one recorded d4; an ability check and a
	// preview add nothing.
	save := game.ActionIntent{ActorID: mira, Kind: srd521.SavingThrow, Ability: "wisdom"}
	savePreview := prepare(save)
	if !strings.Contains(strings.Join(savePreview.Options, " "), "Bless: add 1d4 to this saving throw") || dice.calls != 0 {
		t.Fatalf("save preview: %+v calls=%d", savePreview, dice.calls)
	}
	dice.values = []int{9, 2}
	saved := confirm(request(save, mira))
	check := receiptAs[srd521.CheckReceipt](t, saved)
	if check.Bless == nil || check.Bless.CastID != first.ActionID.String() || check.Bless.Die != 3 || check.Total != 10+check.Modifier.Value+3 || dice.calls != 2 {
		t.Fatalf("saving throw: %+v calls=%d", check, dice.calls)
	}
	dice.calls, dice.values = 0, []int{9, 2}
	ability := confirm(request(game.ActionIntent{ActorID: mira, Kind: srd521.AbilityCheck, Ability: "wisdom"}, uuid.Nil))
	if got := receiptAs[srd521.CheckReceipt](t, ability); got.Bless != nil || dice.calls != 1 {
		t.Fatalf("ability check used Bless: %+v calls=%d", got, dice.calls)
	}

	// Equal casts do not stack: the latest applies, the earlier one resumes.
	second := request(blessIntent(iona), uuid.Nil, bram, foe)
	confirm(second)
	if effect(bram) != second.ActionID || effect(guard) != first.ActionID || effect(foe) != second.ActionID {
		t.Fatal("latest equal cast not selected per recipient")
	}

	// When the later cast expires first, the earlier live one applies again.
	shift := func(seconds int) {
		t.Helper()
		exec(`UPDATE concentration_casts SET started_at=started_at+$2,expires_at=expires_at+$2 WHERE id=$1`, second.ActionID, seconds)
	}
	now30, err := game.ReadSpellClock(ctx, testPool, campaign)
	must(err)
	shift(-30)
	resumed, err := game.ReadBlessEffect(ctx, testPool, campaign, bram, now30+30)
	must(err)
	if resumed == nil || resumed.ID != first.ActionID || resumed.ExpiresAt != now30+60 {
		t.Fatalf("earlier cast did not resume with its own expiry: %+v", resumed)
	}
	shift(30)

	// The Fighter's attack and the blessed foe's attack each add one d4.
	attackIntent := game.ActionIntent{ActorID: bram, Kind: srd521.MartialAttack, EntryID: weapon.String()}
	dice.calls, dice.values = 0, []int{19, 0}
	confirm(request(game.ActionIntent{ActorID: bram, Kind: "combat-start", EntryID: weapon.String()}, foe))
	attackPreview := prepare(attackIntent)
	if !strings.Contains(strings.Join(attackPreview.Options, " "), "Bless: add 1d4 to this attack roll") {
		t.Fatalf("attack preview: %+v", attackPreview)
	}
	dice.calls, dice.values = 0, []int{4, 3, 2}
	swung := confirm(request(attackIntent, foe))
	attack := receiptAs[srd521.AttackReceipt](t, swung)
	if attack.Bless == nil || attack.Bless.CastID != second.ActionID.String() || attack.Bless.Die != 4 || attack.Total != 5+attack.Modifier.Value+4 || attack.Outcome != "hit" || dice.calls != 3 {
		t.Fatalf("attack: %+v calls=%d", attack, dice.calls)
	}
	dice.calls, dice.values = 0, []int{2, 1}
	ended := confirm(request(game.ActionIntent{ActorID: bram, Kind: "combat-end-turn"}, uuid.Nil))
	var turn struct {
		Attacks []srd521.AttackReceipt `json:"npc_receipts"`
	}
	must(json.Unmarshal(ended.AppliedToolCalls[0].Result, &turn))
	if len(turn.Attacks) != 1 || turn.Attacks[0].Bless == nil || turn.Attacks[0].Bless.CastID != second.ActionID.String() || turn.Attacks[0].Bless.Die != 2 || turn.Attacks[0].Total != 3+turn.Attacks[0].Modifier.Value+2 {
		t.Fatalf("blessed foe attack: %+v", turn.Attacks)
	}

	// Another character cannot act during the Fighter's encounter, so the
	// fixture removes it before the remaining checks.
	exec(`UPDATE session_logs SET tool_calls='[]' WHERE campaign_id=$1 AND tool_calls::text LIKE '%"encounter":%'`, campaign)
	// Ending the later cast removes only its links; the earlier one applies.
	confirm(request(game.ActionIntent{ActorID: iona, Kind: srd521.EndConcentration}, uuid.Nil))
	if effect(bram) != first.ActionID || effect(foe) != uuid.Nil || effect(mira) != first.ActionID {
		t.Fatal("ending one caster's effect changed another's")
	}

	// The caster's Constitution save for her own concentration adds the d4.
	tx, err := testPool.Begin(ctx)
	must(err)
	dice.calls, dice.values = 0, []int{5, 3}
	concentration, err := engine.ApplyConcentrationEvents(ctx, tx, campaign, mira, 10, []srd521.ConcentrationEvent{{Kind: srd521.ConcentrationDamageSource, SourceID: "hit", Damage: 2, HPAfter: 8}}, dice)
	must(err)
	must(tx.Commit(ctx))
	if len(concentration) != 1 || concentration[0].Check == nil || concentration[0].Check.Bless == nil || concentration[0].Check.Bless.Die != 4 || concentration[0].Check.Total != 6+concentration[0].Check.Modifier.Value+4 || effect(mira) != first.ActionID {
		t.Fatalf("concentration save: %+v", concentration)
	}

	// A blessed character's Death Saving Throw adds the d4 to reach 10.
	exec(`UPDATE player_characters SET hp=0,stats=jsonb_set(stats,'{srd521_conditions}','{"prone":true,"unconscious":true}') WHERE id=$1`, bram)
	dice.calls, dice.values = 0, []int{6, 2}
	death := confirm(request(game.ActionIntent{ActorID: bram, Kind: srd521.DeathSave}, uuid.Nil))
	roll := receiptAs[srd521.ZeroHPReceipt](t, death)
	if roll.Die != 7 || roll.Bless == nil || roll.Bless.Die != 3 || roll.Total != 10 || roll.Outcome != "success" {
		t.Fatalf("death save: %+v", roll)
	}

	// Replacing the caster's concentration removes her links only.
	faith := request(game.ActionIntent{ActorID: mira, Kind: srd521.SpellCast, EntryID: "shield-of-faith", SlotLevel: 1}, mira)
	confirm(faith)
	for _, recipient := range []uuid.UUID{mira, bram, guard} {
		if effect(recipient) != uuid.Nil {
			t.Fatalf("replaced Bless still affects %s", recipient)
		}
	}
	must(testPool.QueryRow(ctx, `SELECT count(*) FROM concentration_recipients WHERE cast_id=$1`, first.ActionID).Scan(&links))
	if links != 0 {
		t.Fatalf("replaced links=%d", links)
	}

	// Sixty campaign seconds end the effect exactly, with no extra action.
	confirm(request(game.ActionIntent{ActorID: iona, Kind: srd521.LongRest}, uuid.Nil))
	timed := request(blessIntent(iona), uuid.Nil, iona, guard)
	confirm(timed)
	now, err := game.ReadSpellClock(ctx, testPool, campaign)
	must(err)
	for at, wantEffect := range map[int]bool{now: true, now + 59: true, now + 60: false} {
		e, err := game.ReadBlessEffect(ctx, testPool, campaign, guard, at)
		must(err)
		if (e != nil) != wantEffect {
			t.Fatalf("expiry at %d: %+v", at-now, e)
		}
	}
	confirm(request(game.ActionIntent{ActorID: iona, Kind: srd521.WaitMinute}, uuid.Nil))
	var concentrating bool
	must(testPool.QueryRow(ctx, `SELECT COALESCE(stats#>'{srd521,casting,concentration}','null') <> 'null' FROM player_characters WHERE id=$1`, iona).Scan(&concentrating))
	if concentrating || effect(guard) != uuid.Nil {
		t.Fatal("expired Bless survived")
	}
	var kept bool
	must(testPool.QueryRow(ctx, `SELECT stats->'custom'='{"keep":7}'::jsonb FROM player_characters WHERE id=$1`, iona).Scan(&kept))
	if !kept {
		t.Fatal("unrelated JSON lost")
	}

	// Without the explicit entitlement the recorded preparation grants nothing.
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,isolated_bless}','false') WHERE id=$1`, mira)
	if p := prepare(blessIntent(mira)); p.Available || len(p.Targets) != 0 {
		t.Fatalf("unentitled caster: %+v", p)
	}
}

func TestIntegrationPaladinBlessOwnSlotAndFourRecipients(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.entitleCasting([]string{srd521.BlessSpell}, nil)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,profile}','"paladin-cast-isolated-v1"') WHERE id=$1`, f.actor)
	const entry = srd521.PaladinBlessEntry
	ids := []uuid.UUID{f.actor}
	for i := 0; i < 4; i++ {
		var id uuid.UUID
		facts := encodeJSON(t, map[string]any{"profile": "bless-isolated-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 30, "line_of_sight": true, "cover": "half"})
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,$2,37,true,$3,jsonb_build_object('srd521_bless',$4::jsonb)) RETURNING id`, f.campaign, fmt.Sprintf("Known %d", i), f.location(), facts).Scan(&id))
		f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1::uuid,MAX(turn_number)+1,'Arrive','game_action','A creature waits.',$2::uuid[] FROM session_logs WHERE campaign_id=$1`, f.campaign, []uuid.UUID{id})
		ids = append(ids, id)
	}
	f.refused(castIntent(entry, 2), "Holy Symbol")
	symbol := f.item("Holy Symbol", `{"srd521_id":"holy-symbol","value_gp":4}`, true)
	f.refused(castIntent(entry, 2), "Holy Symbol")
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','5') WHERE id=$1`, symbol)
	f.refused(castIntent(entry, 3), "no Paladin slot")
	p := f.cast(entry, 2)
	if !p.Available || p.MaxTargets != 4 || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) {
		t.Fatalf("Paladin Bless: %+v", p)
	}
	req := f.request(p, uuid.Nil)
	req.TargetIDs = ids
	before := campaignSnapshot(t, f.campaign)
	if _, err := f.engine().ConfirmAction(t.Context(), f.campaign, req); err == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("five-target request was not refused atomically")
	}
	req.TargetIDs = ids[:4]
	f.rollsBack(req, nil, append(append([][2]string{}, actionStages...), [2]string{"concentration_recipients", "INSERT"})...)
	req, result := f.races(req)
	r := receiptAs[srd521.EffectReceipt](t, result)
	if r.After == nil || r.After.BlessSlot != 2 || r.After.CastSlotLevel != 2 || len(r.After.RecipientIDs) != 4 || f.ledger().SlotsSpent[1] != 1 ||
		f.number(`SELECT count(*) FROM concentration_recipients WHERE cast_id=$1`, req.ActionID) != 4 {
		t.Fatalf("actual cast: %+v", r)
	}
	f.replays(req, result)
	for _, id := range ids[:4] {
		effect, err := game.ReadBlessEffect(t.Context(), testPool, f.campaign, id, f.clock())
		if err != nil || effect == nil || effect.ID != req.ActionID {
			t.Fatalf("canonical link missing: %+v %v", effect, err)
		}
	}
	ability := f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if strings.Contains(strings.Join(ability.Options, " "), "Bless") {
		t.Fatalf("Bless affected ability check: %+v", ability)
	}
	// Reprojection must retain the Paladin's own cast without a Cleric Casting.Choices fixture.
	sheet := f.sheet()
	if sheet.Concentration == nil || sheet.Concentration.BlessSlot != 2 || sheet.Concentration.CastSlotLevel != 2 {
		t.Fatalf("reload: %+v", sheet.Concentration)
	}
}

// A class record Cleric casts Bless with its own slots, and Shield of Faith on
// itself; the Life Domain prepares Bless outside the count.
func TestIntegrationClassClericBlessAndShieldOfFaith(t *testing.T) {
	f := newResourceTable(t, "cleric", 5, 10)
	f.entitleCasting([]string{srd521.ShieldOfFaithSpell}, nil)
	f.spend(map[string]any{"subclass": srd521.LifeDomain})
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,profile}',to_jsonb($2::text)) WHERE id=$1`, f.actor, srd521.ClericCastProfile)
	f.item("Holy Symbol", `{"srd521_id":"holy-symbol"}`, true)
	f.refused(castIntent(srd521.PaladinBlessEntry, 1), "not available to this caster")
	f.refused(castIntent(srd521.ClericBlessEntry, 4), "no Cleric slot")
	armor := f.sheet().Defenses["armor-class"].Value

	p := f.cast(srd521.ClericBlessEntry, 3)
	if !p.Available || p.MaxTargets != 5 {
		t.Fatalf("Cleric Bless: %+v", p)
	}
	req := f.request(p, uuid.Nil)
	req.TargetIDs = []uuid.UUID{f.actor}
	f.roll(req)
	bless, err := game.ReadBlessEffect(t.Context(), testPool, f.campaign, f.actor, f.clock())
	if err != nil || bless == nil || bless.ID != req.ActionID || f.ledger().SlotsSpent[2] != 1 {
		t.Fatalf("link %+v %v, slots %v", bless, err, f.ledger().SlotsSpent)
	}

	// Shield of Faith replaces it: the +2 applies and the old link is gone.
	f.roll(f.request(f.cast(srd521.ShieldOfFaithSpell, 1), f.actor))
	if bless, err = game.ReadBlessEffect(t.Context(), testPool, f.campaign, f.actor, f.clock()); err != nil || bless != nil {
		t.Fatalf("Bless still applies: %+v %v", bless, err)
	}
	if got := f.sheet().Defenses["armor-class"].Value; got != armor+2 {
		t.Fatalf("Shield of Faith AC %d, was %d", got, armor)
	}
}
