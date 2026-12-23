//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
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

func TestIntegrationCounterspellWindow(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Counterspell fixture", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	must(err)
	campaign := dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := testPool.Exec(ctx, sql, args...)
		must(err)
	}
	var location, elsewhere uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Vault','room') RETURNING id`, campaign).Scan(&location))
	must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Stair','room') RETURNING id`, campaign).Scan(&elsewhere))
	cleric, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	must(err)
	stats, err := cleric.Stats()
	must(err)
	character := func(name string) uuid.UUID {
		t.Helper()
		pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: name, Stats: stats, Hp: 10, MaxHp: 10, Level: 1, Status: "active", Abilities: []byte(`[]`)})
		must(err)
		id := dbutil.FromPgtype(pc.ID)
		exec(`UPDATE player_characters SET hp=2,current_location_id=$2,stats=stats||'{"custom":{"keep":7}}'::jsonb WHERE id=$1`, id, location)
		return id
	}
	mira, iona := character("Mira"), character("Iona")

	encode := func(value any) string {
		t.Helper()
		raw, err := json.Marshal(value)
		must(err)
		return string(raw)
	}
	ruling := func(edit func(map[string]any)) string {
		facts := map[string]any{"profile": "counterspell-isolated-v1", "actor_ids": []uuid.UUID{mira}, "location_id": location, "hidden": false, "distance_feet": 60, "line_of_sight": true, "cover": "half", "prepared": true, "somatic": true, "reaction_available": true, "level_3_slots": 1, "save_dc": 14}
		if edit != nil {
			edit(facts)
		}
		return encode(facts)
	}
	var adept uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,'Veiled adept',37,true,$2,jsonb_build_object('srd521_counterspell',$3::jsonb)) RETURNING id`, campaign, location, ruling(nil)).Scan(&adept))
	exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) VALUES($1,1,'Arrive','game_action','A known creature.',$2)`, campaign, []uuid.UUID{adept})
	setRuling := func(edit func(map[string]any)) {
		t.Helper()
		exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_counterspell}',$2::jsonb) WHERE id=$1`, adept, ruling(edit))
	}

	dice := &lifecycleIntegrationDice{}
	newEngine := func() *engine.Engine {
		e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
		must(err)
		return e
	}
	stored := func(intent game.ActionIntent) *game.StoredAction {
		t.Helper()
		c, p, err := game.ReadActionSnapshot(ctx, testPool, campaign, intent.ActorID, testUserID, false)
		must(err)
		a, err := game.PrepareStoredAction(ctx, testPool, c, p, intent, false)
		must(err)
		return a
	}
	cure := game.ActionIntent{ActorID: mira, Kind: srd521.SpellCast, EntryID: "cure-wounds", SlotLevel: 1}
	request := func(intent game.ActionIntent, target uuid.UUID) engine.PreparedAction {
		t.Helper()
		p := stored(intent).Preview
		if !p.Available {
			t.Fatalf("unavailable: %s: %s", intent.Kind, p.Reason)
		}
		return engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: target}
	}
	confirm := func(r engine.PreparedAction) *engine.TurnResult {
		t.Helper()
		v, err := newEngine().ConfirmAction(ctx, campaign, r)
		must(err)
		return v
	}
	state := func() (hp, slots int, pending, reaction string, reactorSlots int) {
		t.Helper()
		must(testPool.QueryRow(ctx, `SELECT hp,(stats#>>'{srd521,casting,slots}')::int,COALESCE(stats#>>'{srd521,casting,pending_cast,id}','') FROM player_characters WHERE id=$1`, mira).Scan(&hp, &slots, &pending))
		must(testPool.QueryRow(ctx, `SELECT properties#>>'{srd521_counterspell,reaction_available}',(properties#>>'{srd521_counterspell,level_3_slots}')::int FROM npcs WHERE id=$1`, adept).Scan(&reaction, &reactorSlots))
		return
	}
	restore := func() {
		t.Helper()
		exec(`UPDATE player_characters SET hp=2,stats=jsonb_set(stats,'{srd521,casting,slots}','2') WHERE id=$1`, mira)
		setRuling(nil)
	}

	// An unavailable reaction, missing components, an unseen, distant, covered,
	// foreign, absent or hidden reactor opens no window.
	for name, edit := range map[string]func(map[string]any){
		"spent reaction": func(f map[string]any) { f["reaction_available"] = false },
		"no slot":        func(f map[string]any) { f["level_3_slots"] = 0 },
		"no somatic":     func(f map[string]any) { f["somatic"] = false },
		"unprepared":     func(f map[string]any) { f["prepared"] = false },
		"unseen":         func(f map[string]any) { f["line_of_sight"] = false },
		"out of range":   func(f map[string]any) { f["distance_feet"] = 61 },
		"total cover":    func(f map[string]any) { f["cover"] = "total" },
		"other caster":   func(f map[string]any) { f["actor_ids"] = []uuid.UUID{iona} },
		"other scene":    func(f map[string]any) { f["location_id"] = elsewhere },
		"hidden":         func(f map[string]any) { f["hidden"] = true },
		"hidden unclear": func(f map[string]any) { f["hidden"], f["save_dc"] = true, nil },
	} {
		setRuling(edit)
		if a := stored(cure); !a.Preview.Available || a.Counterspell != nil {
			t.Fatalf("%s: %+v %+v", name, a.Preview, a.Counterspell)
		}
	}
	// Unknown facts and two eligible reactors fail closed without naming the
	// creature or its spell.
	failsClosed := func(name string) {
		t.Helper()
		p := stored(cure).Preview
		if p.Available || !strings.Contains(p.Reason, "needs clarification") || strings.Contains(encode(p), "Counterspell") || strings.Contains(p.Reason, "adept") {
			t.Fatalf("%s: %+v", name, p)
		}
	}
	for name, edit := range map[string]func(map[string]any){
		"missing":       func(f map[string]any) { delete(f, "somatic") },
		"extra":         func(f map[string]any) { f["priority"] = 1 },
		"null":          func(f map[string]any) { f["line_of_sight"] = nil },
		"text":          func(f map[string]any) { f["save_dc"] = "14" },
		"unknown cover": func(f map[string]any) { f["cover"] = "foggy" },
		"zero DC":       func(f map[string]any) { f["save_dc"] = 0 },
		"profile":       func(f map[string]any) { f["profile"] = "counterspell-v2" },
	} {
		setRuling(edit)
		failsClosed(name)
	}
	setRuling(nil)
	var twin uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,'Second adept',5,true,$2,jsonb_build_object('srd521_counterspell',$3::jsonb)) RETURNING id`, campaign, location, ruling(nil)).Scan(&twin))
	// An unmet creature is neither a reactor nor a reason to refuse.
	if a := stored(cure); !a.Preview.Available || a.Counterspell == nil || a.Counterspell.ID != adept {
		t.Fatalf("unmet creature considered: %+v", a.Preview)
	}
	exec(`UPDATE session_logs SET npcs_involved=$2 WHERE campaign_id=$1 AND turn_number=1`, campaign, []uuid.UUID{adept, twin})
	failsClosed("two reactors")
	exec(`DELETE FROM npcs WHERE id=$1`, twin)

	// The preview says nothing about a creature's unused spell, and never rolls.
	preview := stored(cure).Preview
	if raw := encode(preview); strings.Contains(raw, "Counterspell") || strings.Contains(raw, "adept") || dice.calls != 0 {
		t.Fatalf("preview disclosed: %s", raw)
	}
	// A reactor change after the preview makes the confirmation stale.
	stale := request(cure, mira)
	setRuling(func(f map[string]any) { f["distance_feet"] = 30 })
	if _, err := newEngine().ConfirmAction(ctx, campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale reactor accepted: %v", err)
	}
	setRuling(nil)

	// Starting the cast spends the casting time only. A failed history write
	// leaves nothing behind, and a replay returns the saved receipt.
	begin := request(cure, mira)
	before := campaignSnapshot(t, campaign)
	undo := rejectHistory(t, "Casting Cure Wounds is interrupted")
	_, failure := newEngine().ConfirmAction(ctx, campaign, begin)
	undo()
	if failure == nil || campaignSnapshot(t, campaign) != before {
		t.Fatalf("history failure partially committed: %v", failure)
	}
	started := confirm(begin)
	if !sameTurnResult(started, confirm(begin)) {
		t.Fatal("replayed start changed")
	}
	attempt := receiptAs[srd521.CounterspellReceipt](t, started)
	hp, slots, pending, reaction, reactorSlots := state()
	if attempt.Status != srd521.CounterspellPending || attempt.AttemptID != begin.ActionID.String() || attempt.Reactor != "Veiled adept" || hp != 2 || slots != 2 || pending != begin.ActionID.String() || reaction != "true" || reactorSlots != 1 || dice.calls != 0 {
		t.Fatalf("pending: %+v hp=%d slots=%d pending=%q", attempt, hp, slots, pending)
	}
	// Reload restores the exact attempt, and holds every other action.
	_, pc, err := game.ReadActionSnapshot(ctx, testPool, campaign, mira, testUserID, false)
	must(err)
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	must(err)
	if sheet.PendingCast == nil || sheet.PendingCast.ID != begin.ActionID.String() || sheet.PendingCast.Reactor != "Veiled adept" {
		t.Fatalf("reload: %+v", sheet.PendingCast)
	}
	for _, intent := range []game.ActionIntent{
		cure, {ActorID: mira, Kind: srd521.WaitMinute}, {ActorID: mira, Kind: srd521.LongRest},
		{ActorID: mira, Kind: srd521.SavingThrow, Ability: "wisdom"}, {ActorID: iona, Kind: srd521.WaitMinute},
		{ActorID: iona, Kind: srd521.CounterspellDecline, EntryID: begin.ActionID.String()},
	} {
		if p := stored(intent).Preview; p.Available {
			t.Fatalf("%s open while a cast is pending", intent.Kind)
		}
	}

	react := game.ActionIntent{ActorID: mira, Kind: srd521.CounterspellReact, EntryID: begin.ActionID.String()}
	decline := game.ActionIntent{ActorID: mira, Kind: srd521.CounterspellDecline, EntryID: begin.ActionID.String()}
	for _, entry := range []string{"", uuid.NewString()} {
		other := react
		other.EntryID = entry
		if stored(other).Preview.Available {
			t.Fatalf("attempt %q accepted", entry)
		}
	}
	// The authorized HTTP preview shows the choice without the reactor's
	// private numbers.
	logger := log.New(io.Discard)
	ch := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: logger}
	owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
	router := chi.NewRouter()
	router.Use(auth.NewNoOpMiddleware(testUserID).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		campaignRoutes := owner.CampaignRoutes(r)
		campaignRoutes.Get("/character/action-preview", ch.PreviewAction)
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/campaigns/"+campaign.String()+"/character/action-preview?actor_id="+mira.String()+"&kind=counterspell-react&entry_id="+begin.ActionID.String(), nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "casts Counterspell") || strings.Contains(rec.Body.String(), "14") && strings.Contains(rec.Body.String(), "DC") {
		t.Fatalf("HTTP preview: %d %s", rec.Code, rec.Body.String())
	}
	// The TUI acts as the current character, Iona, who has nothing pending, and
	// says how to decide for Mira.
	if p, err := newEngine().PreviewCounterspell(ctx, campaign, "react"); err != nil || p.Available || !strings.HasSuffix(p.Reason, "/as Mira /counterspell react") {
		t.Fatalf("TUI preparation for the current character: %+v %v", p, err)
	}
	if p, err := newEngine().PreviewCounterspell(engine.WithActor(ctx, mira), campaign, "react"); err != nil || !p.Available || p.Intent.EntryID != begin.ActionID.String() || dice.calls != 0 {
		t.Fatalf("TUI preparation: %+v %v", p, err)
	}
	// A free-text turn waits for the decision, over both turn paths, and saves
	// nothing.
	held := campaignSnapshot(t, campaign)
	waits := func(err error) {
		t.Helper()
		var refused engine.PlayerCannotActError
		if !errors.As(err, &refused) || !strings.Contains(refused.Reason, "waiting for a Counterspell decision") {
			t.Fatalf("free-text turn while pending: %v", err)
		}
	}
	_, turnErr := newEngine().ProcessTurn(ctx, campaign, "I open the door.")
	waits(turnErr)
	events, err := newEngine().ProcessTurnStream(ctx, campaign, "I open the door.")
	must(err)
	var streamErr error
	for event := range events {
		if event.Type == "error" {
			streamErr = event.Err
		}
	}
	waits(streamErr)
	var turns int
	must(testPool.QueryRow(ctx, `SELECT count(*) FROM turn_attempts WHERE campaign_id=$1 AND player_input='I open the door.'`, campaign).Scan(&turns))
	if turns != 0 || campaignSnapshot(t, campaign) != held {
		t.Fatalf("a held turn wrote state: %d attempts", turns)
	}
	forged := request(react, adept)
	if _, err := newEngine().ConfirmAction(ctx, campaign, forged); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("forged target accepted: %v", err)
	}
	// A reactor that loses its reaction while the cast is pending can only be
	// declined, and a decision prepared before the change is stale.
	prepared := request(react, uuid.Nil)
	setRuling(func(f map[string]any) { f["reaction_available"] = false })
	if _, err := newEngine().ConfirmAction(ctx, campaign, prepared); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale reaction accepted: %v", err)
	}
	if stored(react).Preview.Available || !stored(decline).Preview.Available {
		t.Fatal("lost reaction still offered")
	}
	setRuling(nil)

	// A failed save wastes the Magic action and keeps the slot. The whole
	// outcome rolls back together, then commits once under racing retries.
	countered := request(react, uuid.Nil)
	before = campaignSnapshot(t, campaign)
	undo = rejectHistory(t, "casts Counterspell")
	dice.values = []int{0}
	_, failure = newEngine().ConfirmAction(ctx, campaign, countered)
	undo()
	if failure == nil || campaignSnapshot(t, campaign) != before {
		t.Fatalf("history failure partially committed: %v", failure)
	}
	dice.calls, dice.values = 0, []int{0, 0, 0}
	var wg sync.WaitGroup
	raced := make([]error, 2)
	for i := range raced {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, raced[i] = newEngine().ConfirmAction(ctx, campaign, countered)
		}(i)
	}
	wg.Wait()
	for _, err := range raced {
		if err != nil && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	result := confirm(countered)
	outcome := receiptAs[srd521.CounterspellReceipt](t, result)
	hp, slots, pending, reaction, reactorSlots = state()
	if outcome.Status != srd521.CounterspellCountered || outcome.Spell != nil || outcome.Check == nil || outcome.Check.DC != nil || hp != 2 || slots != 2 || pending != "" || reaction != "false" || reactorSlots != 0 || dice.calls != 1 {
		t.Fatalf("countered: %+v hp=%d slots=%d pending=%q reaction=%s/%d calls=%d", outcome, hp, slots, pending, reaction, reactorSlots, dice.calls)
	}
	if raw := string(result.AppliedToolCalls[0].Result); strings.Contains(raw, "save_dc") || strings.Contains(raw, "level_3_slots") || strings.Contains(raw, `"dc"`) {
		t.Fatalf("receipt disclosed reactor facts: %s", raw)
	}
	second := countered
	second.ActionID = uuid.New()
	if _, err := newEngine().ConfirmAction(ctx, campaign, second); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("second decision accepted: %v", err)
	}
	// With its reaction spent the adept opens no further window.
	dice.calls, dice.values = 0, []int{0, 0}
	plain := confirm(request(cure, mira))
	if got := receiptAs[srd521.SpellReceipt](t, plain); got.Healing != 5 || got.SlotsAfter != 1 {
		t.Fatalf("unsuspended cast: %+v", got)
	}

	// A successful save resumes the original cast, which heals and spends once.
	restore()
	begin = request(cure, mira)
	confirm(begin)
	react.EntryID, decline.EntryID = begin.ActionID.String(), begin.ActionID.String()
	dice.calls, dice.values = 0, []int{19, 1, 2}
	resumed := request(react, uuid.Nil)
	done := confirm(resumed)
	if !sameTurnResult(done, confirm(resumed)) {
		t.Fatal("replayed resolution changed")
	}
	outcome = receiptAs[srd521.CounterspellReceipt](t, done)
	hp, slots, pending, reaction, reactorSlots = state()
	if outcome.Status != srd521.CounterspellResolved || outcome.Spell == nil || outcome.Spell.Healing != 8 || hp != 10 || slots != 1 || pending != "" || reaction != "false" || reactorSlots != 0 || dice.calls != 3 {
		t.Fatalf("resumed: %+v hp=%d slots=%d calls=%d", outcome, hp, slots, dice.calls)
	}

	// Declining costs the reactor nothing and resolves the original cast.
	restore()
	begin = request(cure, mira)
	confirm(begin)
	decline.EntryID = begin.ActionID.String()
	dice.calls, dice.values = 0, []int{0, 0}
	declined := receiptAs[srd521.CounterspellReceipt](t, confirm(request(decline, uuid.Nil)))
	hp, slots, pending, reaction, reactorSlots = state()
	if declined.Status != srd521.CounterspellResolved || declined.Reacted || declined.Check != nil || hp != 7 || slots != 1 || pending != "" || reaction != "true" || reactorSlots != 1 || dice.calls != 2 {
		t.Fatalf("declined: %+v hp=%d slots=%d", declined, hp, slots)
	}

	// With the attempt resolved, a free-text turn reaches the storyteller.
	storyteller := &qualificationProvider{}
	storyEngine, err := engine.New(testPool, storyteller, config.LLMConfig{})
	must(err)
	if _, err := storyEngine.ProcessTurn(ctx, campaign, "I open the door."); err == nil || errors.Is(err, engine.ErrPlayerCannotAct) || storyteller.calls.Load() != 1 {
		t.Fatalf("free-text turn after the decision: %v model=%d", err, storyteller.calls.Load())
	}

	// A caster at 0 HP holds nothing, and closing the attempt spends nothing.
	restore()
	begin = request(cure, mira)
	confirm(begin)
	decline.EntryID = begin.ActionID.String()
	exec(`UPDATE player_characters SET hp=0 WHERE id=$1`, mira)
	if !stored(game.ActionIntent{ActorID: iona, Kind: srd521.WaitMinute}).Preview.Available {
		t.Fatal("a caster at 0 HP held the campaign")
	}
	dice.calls = 0
	abandoned := receiptAs[srd521.CounterspellReceipt](t, confirm(request(decline, uuid.Nil)))
	hp, slots, pending, _, _ = state()
	if abandoned.Status != srd521.CounterspellAbandoned || hp != 0 || slots != 2 || pending != "" || dice.calls != 0 {
		t.Fatalf("abandoned: %+v", abandoned)
	}
	var kept bool
	must(testPool.QueryRow(ctx, `SELECT stats->'custom'='{"keep":7}'::jsonb FROM player_characters WHERE id=$1`, mira).Scan(&kept))
	if !kept {
		t.Fatal("unrelated JSON lost")
	}

	// In the two-actor encounter the attempt spends the action; the slot limit
	// is spent only when the spell resolves.
	restore()
	exec(`DELETE FROM player_characters WHERE id=$1`, iona)
	exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, adept, mira.String())
	dice.values = []int{19, 0}
	confirm(request(game.ActionIntent{ActorID: mira, Kind: combat.EncounterStart}, adept))
	encounter := func() *combat.Encounter {
		t.Helper()
		e, err := game.ReadEncounter(ctx, testPool, campaign)
		must(err)
		return e
	}
	begin = request(cure, mira)
	confirm(begin)
	if e := encounter(); e.Budget.LeveledCast || e.Budget.Action || e.Budget.SpellSlotSpent || !e.Budget.BonusAction {
		t.Fatalf("pending budget: %+v", e.Budget)
	}
	if stored(game.ActionIntent{ActorID: mira, Kind: combat.EncounterEndTurn}).Preview.Available {
		t.Fatal("turn ended with a pending cast")
	}
	react.EntryID = begin.ActionID.String()
	dice.values = []int{0}
	confirm(request(react, uuid.Nil))
	if e := encounter(); e.Budget.LeveledCast || e.Budget.Action || e.Budget.SpellSlotSpent {
		t.Fatalf("countered budget: %+v", e.Budget)
	}
	// The unspent slot leaves a slotted Bonus Action spell open this turn.
	if p := stored(game.ActionIntent{ActorID: mira, Kind: srd521.SpellCast, EntryID: "shield-of-faith", SlotLevel: 1}).Preview; !p.Available {
		t.Fatalf("countered cast spent the slot limit: %s", p.Reason)
	}
	if stored(cure).Preview.Available {
		t.Fatal("wasted Magic action reused")
	}
	dice.values = []int{0, 0}
	confirm(request(game.ActionIntent{ActorID: mira, Kind: combat.EncounterEndTurn}, uuid.Nil))
	setRuling(nil)
	begin = request(cure, mira)
	confirm(begin)
	decline.EntryID = begin.ActionID.String()
	dice.values = []int{0, 0}
	confirm(request(decline, uuid.Nil))
	if e := encounter(); !e.Budget.LeveledCast || e.Budget.Action || !e.Budget.SpellSlotSpent {
		t.Fatalf("resolved budget: %+v", e.Budget)
	}
}
