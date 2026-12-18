//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationRuledMovement(t *testing.T) {
	for _, level := range []int{5, 6} {
		for _, mode := range []string{"climb", "swim"} {
			for _, difficult := range []bool{false, true} {
				t.Run(fmt.Sprintf("%d/%s/%t", level, mode, difficult), func(t *testing.T) {
					f := newRangerTable(t, level)
					f.act(combat.EncounterStart, "", f.target, 18, 1)
					ctx := context.Background()
					eng := f.featureEngine()
					actorCtx := engine.WithActor(ctx, f.actor)
					if difficult {
						e := f.encounter()
						e.Hail = &combat.SpellHail{CasterID: f.target, Members: []uuid.UUID{f.actor}, Round: e.Round, Turn: e.Turn}
						e.Zone = &combat.SpellZone{CasterID: f.target, Spell: "sleet-storm", Members: []uuid.UUID{f.actor}}
						data, err := json.Marshal(e)
						if err != nil {
							t.Fatal(err)
						}
						f.exec(`UPDATE session_logs SET tool_calls=(SELECT jsonb_agg(CASE WHEN x->'Result' ? 'encounter' THEN jsonb_set(x,'{Result,encounter}',$2::jsonb) ELSE x END) FROM jsonb_array_elements(tool_calls) x) WHERE campaign_id=$1 AND tool_calls::text LIKE '%"encounter":%'`, f.campaign, string(data))
					}
					original := f.encounter().Budget.Movement
					scene, err := eng.RulingScene(ctx, f.campaign, testUserID, f.actor)
					if err != nil || scene.Location == nil || scene.MovementRevision == "" {
						t.Fatalf("scene %+v %v", scene, err)
					}
					rule := game.MovementRuling{Actor: f.actor, Location: *scene.Location, Revision: scene.MovementRevision, Mode: mode, Check: "required-unresolved"}
					if err := eng.DeclareMovementStep(ctx, f.campaign, testUserID, rule); err != nil {
						t.Fatal(err)
					}
					f.refused(game.ActionIntent{Kind: combat.EncounterMove}, "must adjudicate")
					rule.Check = "required-passed"
					if err := eng.DeclareMovementStep(ctx, f.campaign, testUserID, rule); err != nil {
						t.Fatal(err)
					}
					before := campaignSnapshot(t, f.campaign)
					p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterMove})
					cost := 5
					if level < 6 {
						cost += 5
					}
					if difficult {
						cost += 5
					}
					if !p.Available || len(p.Costs) != 1 || p.Costs[0].Amount != cost || p.Encounter != nil || before != campaignSnapshot(t, f.campaign) {
						t.Fatalf("preview: %+v want cost %d", p, cost)
					}
					tui, err := eng.PreviewStep(actorCtx, f.campaign)
					if err != nil || tui.ExpectedRevision != p.ExpectedRevision || tui.Costs[0].Amount != cost {
						t.Fatal("TUI preview differs", err)
					}
					r := f.request(p, uuid.Nil)
					f.rollsBack(r, nil, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
					r, result := f.races(r)
					f.replays(r, result)
					if got := f.encounter().Budget.Movement; got != original-cost {
						t.Fatalf("movement %d want %d", got, original-cost)
					}
					// A consumed special step does not imply the next terrain is walkable.
					f.refused(game.ActionIntent{Kind: combat.EncounterMove}, "Movement ruling changed")
					scene, err = eng.RulingScene(ctx, f.campaign, testUserID, f.actor)
					if err != nil {
						t.Fatal(err)
					}
					rule.Revision, rule.Mode, rule.Check = scene.MovementRevision, "walk", "not-required"
					if err := eng.DeclareMovementStep(ctx, f.campaign, testUserID, rule); err != nil {
						t.Fatal(err)
					}
					// Explicitly switching to walking spends only its own terrain cost.
					walk := f.previewIntent(game.ActionIntent{Kind: combat.EncounterMove})
					walkCost := 5
					if difficult {
						walkCost += 5
					}
					if !walk.Available || walk.Costs[0].Amount != walkCost {
						t.Fatalf("walk %+v", walk)
					}
					f.roll(f.request(walk, uuid.Nil))
				})
			}
		}
	}
}

func TestIntegrationMovementRulingHTTP(t *testing.T) {
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	weapon := c.item("Longsword", "weapon", `{"srd521_id":"longsword"}`, true)
	foe := c.foe(60, "none")
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart, EntryID: weapon.String()}, foe), 14, 0)
	logr := log.New(io.Discard)
	eng := c.engine()
	route := func(user uuid.UUID) http.Handler {
		owner := &handlers.CampaignHandlers{Queries: c.queries, Logger: logr}
		ah := &handlers.ActionHandlers{Engine: eng, Queries: c.queries, Logger: logr}
		ch := &handlers.CharacterHandlers{Queries: c.queries, Pool: testPool, Logger: logr}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := owner.CampaignRoutes(r)
			x.Get("/rulings/scene", ah.RulingScene)
			x.Post("/rulings/movement-step", handlers.AnyRulesWrite, ah.DeclareMovementStep)
			x.Get("/character/action-preview", ch.PreviewAction)
			x.Post("/action/confirm", handlers.AnyRulesWrite, ah.ConfirmAction)
		})
		return r
	}
	call := func(router http.Handler, method, path, body string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+c.campaign.String()+path, strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	owner := route(testUserID)
	scenePath := "/rulings/scene?actor_id=" + c.actor.String()
	var scene game.RulingScene
	c.must(json.Unmarshal([]byte(call(owner, "GET", scenePath, "", 200)), &scene))
	r := game.MovementRuling{Actor: c.actor, Location: c.location, Revision: scene.MovementRevision, Mode: "climb", Check: "not-required"}
	b, err := json.Marshal(r)
	c.must(err)
	before := campaignSnapshot(t, c.campaign)
	call(route(uuid.New()), "POST", "/rulings/movement-step", string(b), 404)
	call(owner, "POST", "/rulings/movement-step", strings.Replace(string(b), scene.MovementRevision, "invented", 1), 409)
	call(owner, "POST", "/rulings/movement-step", strings.TrimSuffix(string(b), "}")+`,"speed":60}`, 422)
	if before != campaignSnapshot(t, c.campaign) {
		t.Fatal("refusal mutated state")
	}
	call(owner, "POST", "/rulings/movement-step", string(b), 204)
	p := c.prepare(game.ActionIntent{Kind: combat.EncounterMove})
	if c.prepare(game.ActionIntent{Kind: combat.EncounterApproach}).Available {
		t.Fatal("ruled step cannot assume a target path")
	}
	stale := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
	r.Check = "required-unresolved"
	b2, err := json.Marshal(r)
	c.must(err)
	call(owner, "POST", "/rulings/movement-step", string(b2), 204)
	c.refused(stale, engine.ErrActionRefresh)
	if c.prepare(game.ActionIntent{Kind: combat.EncounterMove}).Available {
		t.Fatal("unresolved check")
	}
	call(owner, "POST", "/rulings/movement-step", string(b), 204)
	p = c.prepare(game.ActionIntent{Kind: combat.EncounterMove})
	if !p.Available || p.Costs[0].Amount != 10 {
		t.Fatal(p)
	}
	req := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
	encoded, err := json.Marshal(req)
	c.must(err)
	call(owner, "POST", "/action/confirm", string(encoded), 200)
	call(owner, "POST", "/action/confirm", string(encoded), 200)
	call(owner, "POST", "/rulings/movement-step", string(b), 409)
	c.must(json.Unmarshal([]byte(call(owner, "GET", scenePath, "", 200)), &scene))
	r.Revision, r.Mode, r.Check = scene.MovementRevision, "walk", "not-required"
	walk, err := json.Marshal(r)
	c.must(err)
	call(owner, "POST", "/rulings/movement-step", string(walk), 204)
	for range 3 {
		c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterMove}, uuid.Nil))
	}
	c.must(json.Unmarshal([]byte(call(owner, "GET", scenePath, "", 200)), &scene))
	r.Revision, r.Mode = scene.MovementRevision, "climb"
	r.Check = "not-required"
	b, err = json.Marshal(r)
	c.must(err)
	call(owner, "POST", "/rulings/movement-step", string(b), 204)
	before = campaignSnapshot(t, c.campaign)
	if p := c.prepare(game.ActionIntent{Kind: combat.EncounterMove}); p.Available {
		t.Fatal("five feet left cannot buy a ten-foot movement step")
	}
	if before != campaignSnapshot(t, c.campaign) {
		t.Fatal("overspend preview mutated state")
	}
}
