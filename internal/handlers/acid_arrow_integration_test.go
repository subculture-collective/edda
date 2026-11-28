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

// turnPayload is the delayed damage and encounter an encounter action saved.
type turnPayload struct {
	Delayed   []srd521.DelayedDamage `json:"delayed_damage"`
	Encounter *combat.Encounter      `json:"encounter"`
}

func readTurnPayload(t *testing.T, result *engine.TurnResult) turnPayload {
	t.Helper()
	var payload turnPayload
	if err := json.Unmarshal(result.AppliedToolCalls[0].Result, &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestIntegrationAcidArrow(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Acid Arrow fixture", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	must(err)
	campaign := dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	exec := func(sql string, args ...any) {
		t.Helper()
		_, err := testPool.Exec(ctx, sql, args...)
		must(err)
	}
	// A stored, validated fixture: nothing creates or advances this Wizard.
	stats, err := os.ReadFile("../rules/srd521/testdata/wizard3_acid_arrow.json")
	must(err)
	pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: "Vell", Stats: stats, Hp: 20, MaxHp: 20, Level: 3, Experience: 900, Status: "active", Abilities: []byte(`[]`)})
	must(err)
	wizard := dbutil.FromPgtype(pc.ID)
	var location uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Range','room') RETURNING id`, campaign).Scan(&location))
	exec(`UPDATE player_characters SET current_location_id=$2,stats=stats||'{"custom":{"keep":7}}'::jsonb WHERE id=$1`, wizard, location)
	space := func(distance int, sight, cover string) string {
		return fmt.Sprintf(`{"profile":"ordinary-spatial-fixture-v1","actor_id":"%s","distance_feet":%d,"line_of_sight":%s,"cover":"%s"}`, wizard, distance, sight, cover)
	}
	creature := func(name string) uuid.UUID {
		t.Helper()
		var id uuid.UUID
		must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,$2,60,true,$3,jsonb_build_object('srd521_target',$4::jsonb)) RETURNING id`, campaign, name, location, space(30, "true", "half")).Scan(&id))
		return id
	}
	foe, stranger := creature("Training construct"), creature("Unmet construct")
	exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) VALUES($1,1,'Arrive','game_action','A construct waits.',$2)`, campaign, []uuid.UUID{foe})
	setSpace := func(value string) {
		t.Helper()
		exec(`UPDATE npcs SET properties=jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, foe, value)
	}

	dice := &lifecycleIntegrationDice{}
	newEngine := func() *engine.Engine {
		e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
		must(err)
		return e
	}
	prepare := func(intent game.ActionIntent) *game.ActionPreview {
		t.Helper()
		c, p, err := game.ReadActionSnapshot(ctx, testPool, campaign, wizard, testUserID, false)
		must(err)
		a, err := game.PrepareStoredAction(ctx, testPool, c, p, intent, false)
		must(err)
		return a.Preview
	}
	arrow := game.ActionIntent{ActorID: wizard, Kind: srd521.SpellCast, EntryID: srd521.AcidArrowSpell, SlotLevel: 2}
	endTurn := game.ActionIntent{ActorID: wizard, Kind: combat.EncounterEndTurn}
	request := func(intent game.ActionIntent, target uuid.UUID) engine.PreparedAction {
		t.Helper()
		p := prepare(intent)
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
	encounter := func() *combat.Encounter {
		t.Helper()
		e, err := game.ReadEncounter(ctx, testPool, campaign)
		must(err)
		return e
	}
	state := func() (slots, hp int) {
		t.Helper()
		must(testPool.QueryRow(ctx, `SELECT (stats#>>'{srd521,wizard,level_2_slots}')::int FROM player_characters WHERE id=$1`, wizard).Scan(&slots))
		must(testPool.QueryRow(ctx, `SELECT hp FROM npcs WHERE id=$1`, foe).Scan(&hp))
		return
	}

	// Without an encounter there is no known turn to end.
	if p := prepare(arrow); p.Available || !strings.Contains(p.Reason, "needs your turn in an active encounter") {
		t.Fatalf("outside an encounter: %+v", p)
	}
	// The Wizard reaches no Cleric or rest path.
	for _, intent := range []game.ActionIntent{
		{ActorID: wizard, Kind: srd521.SpellCast, EntryID: "cure-wounds", SlotLevel: 1},
		{ActorID: wizard, Kind: srd521.SpellCast, EntryID: srd521.BlessSpell, SlotLevel: 1},
		{ActorID: wizard, Kind: srd521.SpellCast, EntryID: "shield-of-faith", SlotLevel: 1},
		{ActorID: wizard, Kind: srd521.SpellCast, EntryID: srd521.DetectMagicID},
		{ActorID: wizard, Kind: srd521.SpellCast, EntryID: "light:white"},
		{ActorID: wizard, Kind: srd521.WaitMinute}, {ActorID: wizard, Kind: srd521.ShortRest},
		{ActorID: wizard, Kind: srd521.LongRest}, {ActorID: wizard, Kind: srd521.EndConcentration},
		{ActorID: wizard, Kind: srd521.AdvanceLevel, EntryID: "fixed"},
	} {
		if p := prepare(intent); p.Available {
			t.Fatalf("Wizard offered %s %s", intent.Kind, intent.EntryID)
		}
	}
	// Initiative: Wizard first, so the construct's next turn is this round.
	dice.values = []int{19, 0}
	confirm(request(game.ActionIntent{ActorID: wizard, Kind: combat.EncounterStart}, foe))
	dice.calls = 0

	for _, level := range []int{0, 1, 3, 4} {
		other := arrow
		other.SlotLevel = level
		if p := prepare(other); p.Available || !strings.Contains(p.Reason, "level 2 slot only") {
			t.Fatalf("slot %d: %+v", level, p)
		}
	}
	for name, value := range map[string]string{
		"out of range":     space(95, "true", "none"),
		"unseen":           space(30, "false", "none"),
		"total cover":      space(30, "true", "total"),
		"unknown cover":    space(30, "true", "fog"),
		"unknown sight":    space(30, "null", "none"),
		"unknown distance": `{"profile":"ordinary-spatial-fixture-v1","actor_id":"` + wizard.String() + `","line_of_sight":true,"cover":"none"}`,
		"hidden":           strings.TrimSuffix(space(30, "true", "none"), "}") + `,"hidden":true}`,
	} {
		setSpace(value)
		if p := prepare(arrow); p.Available || p.Reason == "" {
			t.Fatalf("%s: %+v", name, p)
		}
	}
	setSpace(space(30, "true", "half"))
	preview := prepare(arrow)
	if !preview.Available || len(preview.Targets) != 1 || preview.Targets[0].ID != foe || preview.Targets[0].ReachFeet != 90 || preview.Modifier.Value != 5 || dice.calls != 0 {
		t.Fatalf("preview: %+v", preview)
	}
	if raw, err := json.Marshal(preview); err != nil || strings.Contains(string(raw), `"hp":60`) || strings.Contains(string(raw), "Unmet") {
		t.Fatalf("preview disclosed: %s", raw)
	}
	// The authorized HTTP adapter refuses forged timing, and the TUI shares
	// the same preparation.
	logger := log.New(io.Discard)
	ah := &handlers.ActionHandlers{Engine: newEngine(), Queries: q, Logger: logger}
	owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
	router := chi.NewRouter()
	router.Use(auth.NewNoOpMiddleware(testUserID).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		campaignRoutes := owner.CampaignRoutes(r)
		campaignRoutes.Post("/action/confirm", handlers.AnyRulesWrite, ah.ConfirmAction)
	})
	for _, field := range []string{`"due_round":9`, `"delayed":null`, `"costs":[]`} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/campaigns/"+campaign.String()+"/action/confirm", strings.NewReader(`{"action_id":"`+uuid.NewString()+`","expected_revision":"forged","intent":{"actor_id":"`+wizard.String()+`","kind":"spell-cast"},`+field+`}`)))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("forged field accepted: %s %d", field, rec.Code)
		}
	}
	if p, err := newEngine().PreviewAcidArrow(ctx, campaign); err != nil || !p.Available || len(p.Targets) != 1 || dice.calls != 0 {
		t.Fatalf("TUI preparation: %+v %v", p, err)
	}

	hit := request(arrow, foe)
	for _, target := range []uuid.UUID{uuid.Nil, wizard, stranger, uuid.New()} {
		bad := hit
		bad.ActionID, bad.TargetID = uuid.New(), target
		if _, err := newEngine().ConfirmAction(ctx, campaign, bad); !errors.Is(err, engine.ErrActionRefresh) {
			t.Fatalf("target %s accepted: %v", target, err)
		}
	}
	setSpace(space(35, "true", "half"))
	if _, err := newEngine().ConfirmAction(ctx, campaign, hit); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale path accepted: %v", err)
	}
	setSpace(space(30, "true", "half"))
	hit = request(arrow, foe)

	// A failed history write rolls back the slot, damage and scheduled event;
	// then racing retries commit one cast.
	before := campaignSnapshot(t, campaign)
	dice.values = []int{14, 0, 1, 2, 3}
	undo := rejectHistory(t, "casts Acid Arrow")
	_, failure := newEngine().ConfirmAction(ctx, campaign, hit)
	undo()
	if failure == nil || campaignSnapshot(t, campaign) != before {
		t.Fatalf("history failure partially committed: %v", failure)
	}
	dice.calls, dice.values = 0, []int{14, 0, 1, 2, 3}
	var wg sync.WaitGroup
	raced := make([]error, 2)
	for i := range raced {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, raced[i] = newEngine().ConfirmAction(ctx, campaign, hit)
		}(i)
	}
	wg.Wait()
	for _, err := range raced {
		if err != nil && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	first := confirm(hit)
	cast := receiptAs[srd521.AcidArrowReceipt](t, first)
	slots, hp := state()
	if cast.Attack.Outcome != "hit" || cast.Attack.Total != 20 || cast.Attack.Damage != 10 || cast.Delayed == nil || cast.Delayed.CastID != hit.ActionID.String() || cast.Delayed.TargetID != foe.String() || cast.Delayed.DueRound != 1 || cast.Delayed.DueTurn != 1 || slots != 1 || hp != 50 || dice.calls != 5 {
		t.Fatalf("hit: %+v slots=%d hp=%d calls=%d", cast, slots, hp, dice.calls)
	}
	if raw := string(first.AppliedToolCalls[0].Result); strings.Contains(raw, `"hp":50`) {
		// The saved encounter keeps NPC HP for the engine; previews and
		// public events must not.
		for _, event := range prepare(endTurn).Encounter.Actors {
			if !event.Player && event.HP != 0 {
				t.Fatalf("preview disclosed creature HP: %+v", event)
			}
		}
	}
	// Reload restores the exact pending event. Previews, other actions on the
	// caster's turn and replays trigger nothing.
	saved := encounter()
	if len(saved.Delayed) != 1 || saved.Delayed[0].Status != srd521.DelayedPending || saved.Delayed[0].CastID != hit.ActionID.String() {
		t.Fatalf("reload: %+v", saved.Delayed)
	}
	ending := prepare(endTurn)
	if !strings.Contains(strings.Join(ending.Options, " "), "pending Acid Arrow deals 2d4") {
		t.Fatalf("end turn preview: %+v", ending.Options)
	}
	confirm(request(game.ActionIntent{ActorID: wizard, Kind: combat.EncounterMove}, uuid.Nil))
	if !sameTurnResult(first, confirm(hit)) || dice.calls != 5 || encounter().Delayed[0].Status != srd521.DelayedPending {
		t.Fatal("caster turn, preview or replay triggered the delayed damage")
	}
	if prepare(arrow).Available {
		t.Fatal("second slotted action in one turn")
	}

	// The construct's turn ends: out of reach it passes, then 2d4 resolves once.
	end := request(endTurn, uuid.Nil)
	before = campaignSnapshot(t, campaign)
	dice.values = []int{3, 2}
	undo = rejectHistory(t, "At the end of Training construct")
	_, failure = newEngine().ConfirmAction(ctx, campaign, end)
	undo()
	if failure == nil || campaignSnapshot(t, campaign) != before {
		t.Fatalf("history failure partially committed the tick: %v", failure)
	}
	dice.calls, dice.values = 0, []int{3, 2}
	ticked := confirm(end)
	payload := readTurnPayload(t, ticked)
	slots, hp = state()
	if len(payload.Delayed) != 1 || payload.Delayed[0].Status != srd521.DelayedResolved || payload.Delayed[0].Damage != 7 || hp != 43 || slots != 1 || dice.calls != 2 || !strings.Contains(ticked.Narrative, "At the end of Training construct's turn, Acid Arrow deals 7 more Acid damage.") {
		t.Fatalf("tick: %+v hp=%d calls=%d %q", payload.Delayed, hp, dice.calls, ticked.Narrative)
	}
	if !sameTurnResult(ticked, confirm(end)) || dice.calls != 2 {
		t.Fatal("replayed tick rolled again")
	}
	dice.calls = 0
	next := confirm(request(endTurn, uuid.Nil))
	if _, hp = state(); hp != 43 || dice.calls != 0 || len(readTurnPayload(t, next).Delayed) != 0 {
		t.Fatalf("second tick: hp=%d calls=%d", hp, dice.calls)
	}

	// A miss splashes half of the initial damage and schedules nothing.
	dice.calls, dice.values = 0, []int{0, 3, 3, 3, 2}
	missed := receiptAs[srd521.AcidArrowReceipt](t, confirm(request(arrow, foe)))
	slots, hp = state()
	if missed.Attack.Outcome != "miss" || missed.Attack.Damage != 7 || missed.Delayed != nil || hp != 36 || slots != 0 || len(encounter().Delayed) != 1 {
		t.Fatalf("miss: %+v hp=%d slots=%d", missed, hp, slots)
	}
	confirm(request(endTurn, uuid.Nil))
	if p := prepare(arrow); p.Available || !strings.Contains(p.Reason, "No level 2 spell slot") {
		t.Fatalf("spent slots: %+v", p)
	}

	// Within 5 feet the ranged attack has Disadvantage.
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,wizard,level_2_slots}','2') WHERE id=$1`, wizard)
	setSpace(space(5, "true", "none"))
	close := prepare(arrow)
	if !strings.Contains(strings.Join(close.Options, " "), "within 5 feet of a foe") {
		t.Fatalf("close range: %+v", close.Options)
	}

	// A Critical Hit at 5 feet rolls 8d4 now; the construct then attacks on its
	// turn, and the undoubled 2d4 resolves when that turn ends.
	dice.calls, dice.values = 0, []int{19, 19, 0, 0, 0, 0, 0, 0, 0, 0}
	critical := receiptAs[srd521.AcidArrowReceipt](t, confirm(request(arrow, foe)))
	_, hp = state()
	if critical.Attack.Outcome != "critical-hit" || critical.Attack.Damage != 8 || len(critical.Attack.D20s) != 2 || hp != 28 || dice.calls != 10 {
		t.Fatalf("critical: %+v hp=%d calls=%d", critical.Attack, hp, dice.calls)
	}
	dice.calls, dice.values = 0, []int{0, 0, 1}
	both := confirm(request(endTurn, uuid.Nil))
	payload = readTurnPayload(t, both)
	if _, hp = state(); hp != 25 || dice.calls != 3 || len(payload.Delayed) != 1 || payload.Delayed[0].Damage != 3 || len(payload.Delayed[0].Dice) != 2 {
		t.Fatalf("critical tick after attack: %+v hp=%d calls=%d", payload.Delayed, hp, dice.calls)
	}
	inOrder(t, both.Narrative, "Unarmed Strike", "Acid Arrow deals 3 more")
	exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,wizard,level_2_slots}','1') WHERE id=$1`, wizard)

	// A cast that defeats the target ends the encounter: the delayed damage is
	// closed with a reason and never applied.
	exec(`UPDATE npcs SET hp=3 WHERE id=$1`, foe)
	dice.calls, dice.values = 0, []int{15, 14, 3, 3, 3, 3}
	lethal := confirm(request(arrow, foe))
	payload = readTurnPayload(t, lethal)
	if _, hp = state(); hp != 0 || payload.Encounter.Status != "completed" || len(payload.Delayed) != 1 || payload.Delayed[0].Status != srd521.DelayedUnavailable || !strings.Contains(payload.Delayed[0].Reason, "not supported") || dice.calls != 6 {
		t.Fatalf("lethal: %+v hp=%d calls=%d", payload, hp, dice.calls)
	}
	for _, event := range encounter().Delayed {
		if event.Status == srd521.DelayedPending {
			t.Fatalf("pending event survived the encounter: %+v", event)
		}
	}
	if p := prepare(arrow); p.Available {
		t.Fatal("cast without an encounter")
	}
	var kept bool
	must(testPool.QueryRow(ctx, `SELECT stats->'custom'='{"keep":7}'::jsonb FROM player_characters WHERE id=$1`, wizard).Scan(&kept))
	if !kept {
		t.Fatal("unrelated JSON lost")
	}
}
