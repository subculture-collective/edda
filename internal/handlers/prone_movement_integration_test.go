//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

func TestIntegrationProneMovement(t *testing.T) {
	c := newClassTable(t, "feat_selection.json", 1, 12, 0, nil)
	foe := c.foe(60, "none")
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, foe), 14, 0)
	for _, step := range []struct {
		kind  string
		left  int
		prone bool
	}{{combat.EncounterDropProne, 30, true}, {combat.EncounterMove, 20, true}, {combat.EncounterStand, 5, false}} {
		before := campaignSnapshot(t, c.campaign)
		req := c.request(game.ActionIntent{Kind: step.kind}, uuid.Nil)
		if before != campaignSnapshot(t, c.campaign) {
			t.Fatal("preview mutated")
		}
		c.rollsBack(req, nil, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
		first := c.confirm(req)
		if c.confirm(req).TurnNumber != first.TurnNumber {
			t.Fatal("retry")
		}
		e, err := game.ReadEncounter(context.Background(), testPool, c.campaign)
		c.must(err)
		if e.Budget.Movement != step.left || e.Active().IsProne() != step.prone || !e.Budget.Action || !e.Budget.BonusAction || c.sheet().Prone != step.prone {
			t.Fatal(step, e.Budget.Movement, e.Active().Conditions)
		}
		req.Intent.EntryID = "burning"
		c.refused(req, engine.ErrActionIDConflict)
	}
}

func TestIntegrationProneCompeting(t *testing.T) {
	c := newClassTable(t, "feat_selection.json", 1, 12, 0, nil)
	ctx := engine.WithActor(context.Background(), c.actor)
	foe := c.foe(60, "none")
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, foe), 14, 0)
	p, err := c.engine().PreviewDropProne(ctx, c.campaign)
	c.must(err)
	if p == nil || !p.Available || len(p.Costs) != 0 {
		t.Fatal("TUI drop unavailable")
	}
	if c.prepare(game.ActionIntent{Kind: combat.EncounterDropProne, Quantity: 30}).Available {
		t.Fatal("forged allowance")
	}
	c.refused(c.request(game.ActionIntent{Kind: combat.EncounterDropProne}, foe), engine.ErrActionRefresh)
	if c.prepare(game.ActionIntent{Kind: combat.EncounterDropProne, EntryID: "burning"}).Available {
		t.Fatal("burning")
	}
	if crawl, err := c.engine().PreviewCrawl(ctx, c.campaign); err != nil || crawl.Available {
		t.Fatal("standing crawl")
	}
	errs := make(chan error, 2)
	for range 2 {
		e := c.engine()
		req := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
		go func() { _, err := e.ConfirmAction(ctx, c.campaign, req); errs <- err }()
	}
	if (<-errs == nil) == (<-errs == nil) {
		t.Fatal("expected one winner")
	}
	if !c.sheet().Prone {
		t.Fatal("private reload")
	}
	crawl, err := c.engine().PreviewCrawl(ctx, c.campaign)
	c.must(err)
	if !crawl.Available || len(crawl.Costs) != 1 || crawl.Costs[0].Amount != 10 {
		t.Fatal("crawl", crawl.Reason)
	}
	c.confirm(c.request(crawl.Intent, uuid.Nil))
	stand, err := c.engine().PreviewStand(ctx, c.campaign)
	c.must(err)
	if !stand.Available || len(stand.Costs) != 1 || stand.Costs[0].Amount != 15 {
		t.Fatal("stand", stand.Reason)
	}
	c.confirm(c.request(stand.Intent, uuid.Nil))
	if c.sheet().Prone {
		t.Fatal("stale Prone")
	}
}

func TestIntegrationProneHTTP(t *testing.T) {
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	weapon := c.item("Longsword", "weapon", `{"srd521_id":"longsword"}`, true)
	foe := c.foe(60, "none")
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart, EntryID: weapon.String()}, foe), 14, 0)
	call := movementHTTP(t, c)
	for _, kind := range []string{combat.EncounterDropProne, combat.EncounterMove, combat.EncounterStand} {
		path := "/character/action-preview?actor_id=" + c.actor.String() + "&kind=" + kind
		call("GET", path+"&speed=60", "", 400)
		before := campaignSnapshot(t, c.campaign)
		var p game.ActionPreview
		c.must(json.Unmarshal([]byte(call("GET", path, "", 200)), &p))
		if !p.Available || p.Intent.Kind != kind || p.Encounter != nil || before != campaignSnapshot(t, c.campaign) {
			t.Fatal(kind, p.Reason)
		}
		body, err := json.Marshal(engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: p.ExpectedRevision})
		c.must(err)
		call("POST", "/action/confirm", string(body), 200)
		call("GET", "/history", "", 200)
		saved := campaignSnapshot(t, c.campaign)
		call("POST", "/action/confirm", string(body), 200)
		if saved != campaignSnapshot(t, c.campaign) || c.sheet().Prone != (kind != combat.EncounterStand) {
			t.Fatal("replay", kind)
		}
	}
}

func campaignActionHTTP(t *testing.T, c *classTable) func(string, string, string, int) string {
	logger := log.New(io.Discard)
	ch := &handlers.CharacterHandlers{Queries: c.queries, Pool: testPool, Logger: logger}
	owner := &handlers.CampaignHandlers{Queries: c.queries, Logger: logger}
	return func(method, path, body string, status int) string {
		t.Helper()
		ah := &handlers.ActionHandlers{Engine: c.engine(), Queries: c.queries, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(testUserID).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := owner.CampaignRoutes(r)
			routes.Get("/character/action-preview", ch.PreviewAction)
			routes.Get("/character/inventory", ch.GetCharacterInventory)
			routes.Get("/history", owner.GetSessionHistory)
			routes.Put("/missile-wand/dawn", handlers.AnyRulesWrite, ah.SetMissileDawn)
			routes.Post("/character/book-check", handlers.AnyRulesWrite, ah.DeclareBookCheck)
			routes.Post("/action/confirm", handlers.AnyRulesWrite, ah.ConfirmAction)
		})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+c.campaign.String()+path, strings.NewReader(body)))
		if rec.Code != status {
			t.Fatalf("%s: %d %.160s", path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
}

func movementHTTP(t *testing.T, c *classTable) func(string, string, string, int) string {
	call := campaignActionHTTP(t, c)
	return func(method, path, body string, status int) string {
		t.Helper()
		raw := call(method, path, body, status)
		for _, field := range []string{`"encounter":{`, `"distance_feet"`, `"instances"`, `"speed"`, `"riding_horse"`, `"mounted_turn"`, `"appropriate_anatomy"`, `"willing"`} {
			if strings.Contains(raw, field) {
				t.Fatalf("%s disclosed %s", path, field)
			}
		}
		return raw
	}
}

func TestIntegrationTerrainStep(t *testing.T) {
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	weapon := c.item("Longsword", "weapon", `{"srd521_id":"longsword"}`, true)
	foe := c.foe(60, "none")
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart, EntryID: weapon.String()}, foe), 14, 0)
	ctx := engine.WithActor(context.Background(), c.actor)
	read := func() *combat.Encounter {
		e, err := game.ReadEncounter(ctx, testPool, c.campaign)
		c.must(err)
		return e
	}
	e := read()
	e.Hail = &combat.SpellHail{CasterID: foe, Members: []uuid.UUID{c.actor}, Round: e.Round, Turn: e.Turn}
	e.Zone = &combat.SpellZone{CasterID: foe, Spell: "sleet-storm", Members: []uuid.UUID{c.actor}}
	data, err := json.Marshal(e)
	c.must(err)
	c.exec(`UPDATE session_logs SET tool_calls=(SELECT jsonb_agg(CASE WHEN x->'Result' ? 'encounter' THEN jsonb_set(x,'{Result,encounter}',$2::jsonb) ELSE x END) FROM jsonb_array_elements(tool_calls) x) WHERE campaign_id=$1 AND tool_calls::text LIKE '%"encounter":%'`, c.campaign, string(data))
	call := movementHTTP(t, c)
	path := "/character/action-preview?actor_id=" + c.actor.String() + "&kind=" + combat.EncounterMove
	call("GET", path+"&terrain=clear", "", 400)
	before := campaignSnapshot(t, c.campaign)
	var p game.ActionPreview
	c.must(json.Unmarshal([]byte(call("GET", path, "", 200)), &p))
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].Amount != 10 || before != campaignSnapshot(t, c.campaign) {
		t.Fatal(p.Reason, p.Costs)
	}
	req := engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: p.ExpectedRevision}
	step, err := c.engine().PreviewStep(ctx, c.campaign)
	c.must(err)
	if !step.Available || step.ExpectedRevision != p.ExpectedRevision || len(step.Costs) != 1 || step.Costs[0].Amount != 10 || step.Encounter != nil {
		t.Fatal("terminal step differs")
	}
	foreign := req
	foreign.Intent.ActorID = uuid.New()
	c.refused(foreign, engine.ErrActionRefresh)
	c.rollsBack(req, nil, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	body, err := json.Marshal(req)
	c.must(err)
	for range 2 {
		raw := call("POST", "/action/confirm", string(body), 200)
		if !strings.Contains(raw, "10 feet of movement") || read().Budget.Movement != 20 {
			t.Fatal("step receipt", raw)
		}
	}
	req.ActionID = uuid.New()
	c.refused(req, engine.ErrActionRefresh)
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterDropProne}, uuid.Nil))
	crawl, err := c.engine().PreviewCrawl(ctx, c.campaign)
	c.must(err)
	if !crawl.Available || len(crawl.Costs) != 1 || crawl.Costs[0].Amount != 15 {
		t.Fatal(crawl.Reason, crawl.Costs)
	}
	errs := make(chan error, 2)
	for range 2 {
		eng := c.engine()
		go func() {
			_, err := eng.ConfirmAction(ctx, c.campaign, engine.PreparedAction{ActionID: uuid.New(), Intent: crawl.Intent, ExpectedRevision: crawl.ExpectedRevision})
			errs <- err
		}()
	}
	if (<-errs == nil) == (<-errs == nil) || read().Budget.Movement != 5 {
		t.Fatal("expected one crawl")
	}
	if next, err := c.engine().PreviewCrawl(ctx, c.campaign); err != nil || next.Available {
		t.Fatal("overspend")
	}
}
