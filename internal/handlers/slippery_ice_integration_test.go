//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type iceWitness struct {
	Trigger string              `json:"trigger"`
	Check   srd521.CheckReceipt `json:"check"`
	Prone   bool                `json:"prone"`
}

func iceReceipts(t *testing.T, r *engine.TurnResult) []iceWitness {
	t.Helper()
	var value struct {
		Ice []iceWitness `json:"slippery_ice"`
	}
	if err := json.Unmarshal(r.AppliedToolCalls[0].Result, &value); err != nil {
		t.Fatal(err)
	}
	return value.Ice
}

func TestIntegrationSlipperyIce(t *testing.T) {
	ctx := context.Background()
	f := newResourceTable(t, "fighter", 1, 13)
	en := f.featureEngine()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	scene := func() *game.RulingScene {
		s, err := en.RulingScene(ctx, f.campaign, testUserID, f.actor)
		f.must(err)
		return s
	}
	declaration := func(transition, kind string) game.MovementRuling {
		s := scene()
		return game.MovementRuling{Actor: f.actor, Location: *s.Location, Revision: s.IceRevision, Mode: "walk", Check: "not-required", Ice: transition, IceStepKind: kind}
	}
	refuse := func(d game.MovementRuling) {
		t.Helper()
		before := campaignSnapshot(t, f.campaign)
		if err := en.DeclareMovementStep(ctx, f.campaign, testUserID, d); err == nil {
			t.Fatal("ruling not refused", d)
		}
		if campaignSnapshot(t, f.campaign) != before {
			t.Fatal("refusal mutated")
		}
	}
	move := func(entry string) *game.ActionPreview {
		return f.previewIntent(game.ActionIntent{Kind: combat.EncounterMove, EntryID: entry})
	}
	review := func(transition string, cost int, entry string) engine.PreparedAction {
		t.Helper()
		d := declaration(transition, combat.EncounterMove)
		f.must(en.DeclareMovementStep(ctx, f.campaign, testUserID, d))
		refuse(d)
		before := campaignSnapshot(t, f.campaign)
		p := move(entry)
		if !p.Available || len(p.Costs) != 1 || p.Costs[0].Amount != cost || !strings.Contains(strings.Join(p.Options, " "), "DC 10 Dexterity") || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("ice step %s %+v", transition, p)
		}
		var terminal *game.ActionPreview
		var err error
		if entry == "crawl" {
			terminal, err = en.PreviewCrawl(engine.WithActor(ctx, f.actor), f.campaign)
		} else {
			terminal, err = en.PreviewStep(engine.WithActor(ctx, f.actor), f.campaign)
		}
		f.must(err)
		if terminal.ExpectedRevision != p.ExpectedRevision || terminal.Costs[0].Amount != cost {
			t.Fatal("terminal preview differs")
		}
		return f.request(p, uuid.Nil)
	}
	if s := scene(); s.IceTracked || s.IceRevision == "" {
		t.Fatal("initial ice scene", s)
	}
	refuse(declaration("stay", combat.EncounterMove))
	d := declaration("enter", combat.EncounterMove)
	if err := en.DeclareMovementStep(ctx, f.campaign, uuid.New(), d); err == nil {
		t.Fatal("foreign ice ruling")
	}
	staleMove := f.request(move(""), uuid.Nil)
	restore := rejectWrite(t, "session_logs", "INSERT")
	refuse(d)
	restore()
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); results <- en.DeclareMovementStep(ctx, f.campaign, testUserID, d) }()
	}
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("ice declaration race success %d", success)
	}
	refuse(d)
	if _, err := en.ConfirmAction(ctx, f.campaign, staleMove); err == nil {
		t.Fatal("old ordinary step consumed after ice ruling")
	}
	if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterApproach}); p.Available {
		t.Fatal("wrong movement path admitted")
	}
	// A well-formed forged nonce is not a completed GM authorization.
	var source string
	f.must(testPool.QueryRow(ctx, `SELECT (stats->'srd521_movement_step')::text FROM player_characters WHERE id=$1`, f.actor).Scan(&source))
	var forged game.MovementRuling
	f.must(json.Unmarshal([]byte(source), &forged))
	fakeID := uuid.New()
	forged.IceID = &fakeID
	raw, err := json.Marshal(forged)
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_movement_step}',$2::jsonb) WHERE id=$1`, f.actor, string(raw))
	if p := move(""); p.Available {
		t.Fatal("forged ice nonce admitted")
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_movement_step}',$2::jsonb) WHERE id=$1`, f.actor, source)
	p := move("")
	if !p.Available || p.Costs[0].Amount != 10 {
		t.Fatal("entry terrain cost", p)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, []int{8}, [2]string{"turn_attempts", "INSERT"}, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	req, result := f.races(req, 8)
	f.replays(req, result)
	receipts := iceReceipts(t, result)
	if len(receipts) != 1 || receipts[0].Trigger != "first-entry" || receipts[0].Check.Total != 10 || receipts[0].Check.Outcome != "success" || receipts[0].Prone {
		t.Fatal("entry boundary", receipts)
	}
	if e := f.encounter(); e.Ice == nil || !e.Ice.Occupied || e.Budget.Movement != 20 {
		t.Fatal("actual committed ice entry", e)
	}
	if move("").Available {
		t.Fatal("unruled movement on tracked ice admitted")
	}
	req = review("leave", 10, "")
	result = f.roll(req)
	if len(iceReceipts(t, result)) != 0 || f.encounter().Ice.Occupied {
		t.Fatal("leave ice rolled or retained occupancy")
	}
	req = review("enter", 10, "")
	result = f.roll(req)
	if len(iceReceipts(t, result)) != 0 || !f.encounter().Ice.Occupied || f.encounter().Budget.Movement != 0 {
		t.Fatal("re-entry repeated save or wrong cost")
	}
	d = declaration("stay", combat.EncounterMove)
	f.must(en.DeclareMovementStep(ctx, f.campaign, testUserID, d))
	if p = move(""); p.Available {
		t.Fatal("overspent ice move admitted")
	}
	end := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	f.rollsBack(end, []int{7}, [2]string{"session_logs", "INSERT"})
	result = f.roll(end, 7)
	f.replays(end, result)
	receipts = iceReceipts(t, result)
	if len(receipts) != 1 || receipts[0].Trigger != "turn-start" || receipts[0].Check.Total != 9 || receipts[0].Check.Outcome != "failure" || !receipts[0].Prone || !f.playerActor().IsProne() {
		t.Fatal("actual own turn start did not apply Prone", receipts)
	}
	if e := f.encounter(); e.Budget.Movement != 30 || e.Ice.LastStart == nil || e.Ice.LastStart.Round != 2 {
		t.Fatal("turn-start budget/ledger wrong", e)
	}
	f.act(combat.EncounterStand, "", uuid.Nil)
	if f.playerActor().IsProne() {
		t.Fatal("ordinary stand did not remove ice Prone")
	}
	req = review("stay", 10, "")
	result = f.roll(req)
	if len(iceReceipts(t, result)) != 0 {
		t.Fatal("stay duplicated the own turn start")
	}
	f.act(combat.EncounterDash, "", uuid.Nil)
	req = review("leave", 10, "")
	result = f.roll(req)
	if len(iceReceipts(t, result)) != 0 {
		t.Fatal("leave rolled")
	}
	req = review("enter", 10, "")
	result = f.roll(req, 8)
	receipts = iceReceipts(t, result)
	if len(receipts) != 1 || receipts[0].Trigger != "first-entry" || receipts[0].Check.Outcome != "success" || f.encounter().Ice.LastEntry.Round != 2 {
		t.Fatal("first entry in a new turn did not resolve independently of the start", receipts)
	}
}

func TestIntegrationSlipperyIceEntryFailure(t *testing.T) {
	ctx := context.Background()
	f := newResourceTable(t, "fighter", 1, 13)
	en := f.featureEngine()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	scene, err := en.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	d := game.MovementRuling{Actor: f.actor, Location: *scene.Location, Revision: scene.IceRevision, Mode: "walk", Check: "not-required", Ice: "enter", IceStepKind: combat.EncounterMove}
	f.must(en.DeclareMovementStep(ctx, f.campaign, testUserID, d))
	plain := game.MovementRuling{Actor: f.actor, Location: *scene.Location, Revision: scene.MovementRevision, Mode: "walk", Check: "not-required"}
	if en.DeclareMovementStep(ctx, f.campaign, testUserID, plain) == nil {
		t.Fatal("normal ruling erased pending known ice")
	}
	r := f.act(combat.EncounterMove, "", uuid.Nil, 7)
	got := iceReceipts(t, r)
	if len(got) != 1 || got[0].Trigger != "first-entry" || got[0].Check.Total != 9 || !got[0].Prone || !f.playerActor().IsProne() || f.encounter().Budget.Movement != 20 || !strings.Contains(r.Narrative, "Moved 5 feet through Difficult Terrain for 10 feet") {
		t.Fatal("walking fall entry cost/receipt", got, r.Narrative)
	}
	scene, err = en.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	d.Revision = scene.IceRevision
	d.Ice = "stay"
	f.must(en.DeclareMovementStep(ctx, f.campaign, testUserID, d))
	p, err := en.PreviewCrawl(engine.WithActor(ctx, f.actor), f.campaign)
	f.must(err)
	if !p.Available || p.Costs[0].Amount != 15 {
		t.Fatalf("actual prone ice crawl %+v", p)
	}
	r = f.roll(f.request(p, uuid.Nil))
	if len(iceReceipts(t, r)) != 0 || f.encounter().Budget.Movement != 5 {
		t.Fatal("crawl charged incorrect terrain or duplicate save")
	}
}

func TestIntegrationSlipperyIceHTTP(t *testing.T) {
	f := newResourceTable(t, "fighter", 1, 13)
	en := f.featureEngine()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	q := statedb.New(testPool)
	logger := log.New(io.Discard)
	router := func(user uuid.UUID) http.Handler {
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Logger: logger, Engine: en}
		ch := &handlers.CharacterHandlers{Queries: q, Logger: logger, Pool: testPool}
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := c.CampaignRoutes(r)
			x.Get("/rulings/scene", a.RulingScene)
			x.Post("/rulings/movement-step", handlers.AnyRulesWrite, a.DeclareMovementStep)
			x.Get("/character/action-preview", ch.PreviewAction)
			x.Post("/action/confirm", handlers.AnyRulesWrite, a.ConfirmAction)
		})
		return r
	}
	call := func(r http.Handler, method, path, body string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	owner := router(testUserID)
	var s game.RulingScene
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/rulings/scene?actor_id="+f.actor.String(), "", 200)), &s))
	d := game.MovementRuling{Actor: f.actor, Location: *s.Location, Revision: s.IceRevision, Mode: "walk", Check: "not-required", Ice: "enter", IceStepKind: combat.EncounterMove}
	raw, err := json.Marshal(d)
	f.must(err)
	before := campaignSnapshot(t, f.campaign)
	call(router(uuid.New()), "POST", "/rulings/movement-step", string(raw), 404)
	call(owner, "POST", "/rulings/movement-step", strings.TrimSuffix(string(raw), "}")+`,"dc":2}`, 422)
	call(owner, "POST", "/rulings/movement-step", strings.Replace(string(raw), d.Revision, "stale", 1), 409)
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("HTTP refusal mutated campaign")
	}
	call(owner, "POST", "/rulings/movement-step", string(raw), 204)
	call(owner, "POST", "/rulings/movement-step", string(raw), 409)
	var p game.ActionPreview
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/character/action-preview?actor_id="+f.actor.String()+"&kind=combat-move", "", 200)), &p))
	if !p.Available || p.Costs[0].Amount != 10 {
		t.Fatal("HTTP preview", p)
	}
	req := f.request(&p, uuid.Nil)
	raw, err = json.Marshal(req)
	f.must(err)
	f.faces.faces = []int{7}
	f.faces.calls = 0
	first := call(owner, "POST", "/action/confirm", string(raw), 200)
	replay := call(owner, "POST", "/action/confirm", string(raw), 200)
	if f.faces.calls != 1 || !strings.Contains(first, "Slippery ice (first-entry)") || !strings.Contains(replay, "Slippery ice (first-entry)") || !f.playerActor().IsProne() {
		t.Fatal("HTTP did not persist actual ice save and retry")
	}
}
