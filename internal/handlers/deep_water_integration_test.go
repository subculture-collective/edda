//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func TestIntegrationDeepWaterSwim(t *testing.T) {
	ctx := context.Background()
	f := newResourceTable(t, "barbarian", 4, 10)
	raw, err := os.ReadFile("../rules/srd521/testdata/barbarian5_fast_movement.json")
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=41,max_hp=41,experience=2700 WHERE id=$1`, f.actor, string(raw))
	e := f.featureEngine()
	p := func() *game.ActionPreview { return f.previewIntent(game.ActionIntent{Kind: srd521.DeepWaterSwimHour}) }
	declare := func(depth int, check string) *game.SwimHourRuling {
		scene, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
		f.must(err)
		if scene.SwimRevision == "" || scene.Location == nil {
			t.Fatal("swim scene unavailable", scene)
		}
		yes := true
		d := game.SwimHourDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.SwimRevision, Depth: &depth, Air: &yes, Continuous: &yes, Check: check}
		if _, err := e.DeclareSwimHour(ctx, f.campaign, uuid.New(), d); err == nil {
			t.Fatal("foreign ruling accepted")
		}
		r, err := e.DeclareSwimHour(ctx, f.campaign, testUserID, d)
		f.must(err)
		if _, err = e.DeclareSwimHour(ctx, f.campaign, testUserID, d); err == nil {
			t.Fatal("stale ruling accepted")
		}
		return r
	}
	if p().Available {
		t.Fatal("implicit exposure")
	}
	declare(101, "required-unresolved")
	if p().Available {
		t.Fatal("unresolved water movement accepted")
	}
	declare(100, "not-required")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{swim_test_change}','true'::jsonb) WHERE id=$1`, f.actor)
	if p().Available {
		t.Fatal("actor basis changed without fresh ruling")
	}
	declare(100, "not-required")
	before := f.clock()
	r100 := receiptAs[srd521.DeepWaterReceipt](t, f.roll(f.request(p(), uuid.Nil)))
	if r100.Save != nil || r100.TimeBefore != before || r100.TimeAfter != before+3600 || f.clock() != before+3600 || p().Available {
		t.Fatal("100ft receipt or repeated exposure", r100)
	}
	declared := declare(101, "required-passed")
	preview := p()
	if !preview.Available {
		t.Fatal(preview)
	}
	if f.previewIntent(game.ActionIntent{Kind: srd521.DeepWaterSwimHour, Quantity: 100}).Available {
		t.Fatal("forged depth")
	}
	term, err := e.PreviewSwimHour(engine.WithActor(ctx, f.actor), f.campaign)
	f.must(err)
	if term.ExpectedRevision != preview.ExpectedRevision {
		t.Fatal("TUI revision mismatch")
	}
	req := f.request(preview, uuid.Nil)
	stale := req
	stale.ExpectedRevision += "bad"
	if _, err = e.ConfirmAction(ctx, f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal("stale confirm", err)
	}
	f.rollsBack(req, []int{1}, [2]string{"session_logs", "INSERT"}, [2]string{"campaign_time", "UPDATE"})
	req, result := f.races(req, 1)
	f.replays(req, result)
	failed := receiptAs[srd521.DeepWaterReceipt](t, result)
	if failed.RulingID != declared.ID.String() || failed.Save == nil || failed.Save.Outcome != "failure" || failed.Save.DC == nil || *failed.Save.DC != 10 || failed.Exhaustion == nil || failed.Exhaustion.After != 1 {
		t.Fatal("actual save and exhaustion", failed)
	}
	declare(101, "not-required")
	passed := receiptAs[srd521.DeepWaterReceipt](t, f.roll(f.request(p(), uuid.Nil), 20))
	if passed.Save == nil || passed.Save.Outcome != "success" || passed.Exhaustion != nil || passed.Save.Modifier.Value != failed.Save.Modifier.Value-2 {
		t.Fatal("actual success/exhaustion penalty", passed)
	}
	scene, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	if len(scene.SwimHistory) != 3 || scene.SwimHistory[1].RulingID != failed.RulingID {
		t.Fatal("private ledger unavailable", scene.SwimHistory)
	}
	if _, err = e.RulingScene(ctx, f.campaign, uuid.New(), f.actor); err == nil {
		t.Fatal("foreign private read")
	}
	if strings.Contains(f.characterBody(), "srd521_swim_history") {
		t.Fatal("raw private ledger disclosed")
	}
	var history string
	f.must(testPool.QueryRow(ctx, `SELECT string_agg(llm_response||tool_calls::text,' ') FROM session_logs WHERE campaign_id=$1`, f.campaign).Scan(&history))
	if strings.Contains(history, failed.RulingID) || strings.Contains(history, "Constitution save") {
		t.Fatal("private save disclosed")
	}
}

func TestIntegrationDeepWaterSwimSpeed(t *testing.T) {
	ctx := context.Background()
	for _, mode := range []string{"roving", "gift", "full-effect", "partial-effect"} {
		t.Run(mode, func(t *testing.T) {
			f := newResourceTable(t, "barbarian", 4, 10)
			if mode == "roving" {
				f = newResourceTable(t, "ranger", 6, 10)
			} else if mode == "gift" {
				f = newWarlockTable(t, 5, map[string]any{"invocations": []string{srd521.FeatureGiftOfTheDepths}}, "chill-touch")
			} else {
				raw, err := os.ReadFile("../rules/srd521/testdata/barbarian5_fast_movement.json")
				f.must(err)
				f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=41,max_hp=41,experience=2700 WHERE id=$1`, f.actor, string(raw))
				circle := newCircleEnv(t, "Deep water caster template")
				var loc, caster uuid.UUID
				f.must(testPool.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&loc))
				f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT $2,user_id,'Caster',stats,hp,max_hp,experience,level,status,abilities,$3 FROM player_characters WHERE id=$1 RETURNING id`, circle.mira, f.campaign, loc).Scan(&caster))
				cast := *circle
				cast.campaign = f.campaign
				cast.location = loc
				cast.mira = caster
				cast.bram = f.actor
				f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, f.actor, cast.encode(cast.targetRuling(5, "none", true)))
				cast.cast(srd521.FreedomOfMovementSpell, 4, f.actor)
				if mode == "partial-effect" {
					now := f.clock() + 1
					f.exec(`UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1`, f.campaign, now/86400+1, now%86400/3600, now%3600/60, now%60)
				}
			}
			e := f.featureEngine()
			scene, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
			f.must(err)
			yes, depth := true, 101
			_, err = e.DeclareSwimHour(ctx, f.campaign, testUserID, game.SwimHourDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.SwimRevision, Depth: &depth, Air: &yes, Continuous: &yes, Check: "not-required"})
			f.must(err)
			p := f.previewIntent(game.ActionIntent{Kind: srd521.DeepWaterSwimHour})
			if !p.Available {
				t.Fatalf("qualified swim refused %+v", p)
			}
			var faces []int
			if mode == "partial-effect" {
				faces = []int{20}
			}
			r := receiptAs[srd521.DeepWaterReceipt](t, f.roll(f.request(p, uuid.Nil), faces...))
			if mode == "partial-effect" {
				if r.Save == nil || r.SwimSpeed != 0 {
					t.Fatal("partial exemption", r)
				}
			} else if r.Save != nil || r.SwimSpeed <= 0 || r.SwimSource == "" {
				t.Fatal("actual swim immunity", r)
			}
			if mode == "full-effect" && r.SwimSourceInstance == "" {
				t.Fatal("missing real effect instance")
			}
		})
	}
}

func TestIntegrationDeepWaterSwimHTTP(t *testing.T) {
	f := newResourceTable(t, "barbarian", 4, 10)
	raw, err := os.ReadFile("../rules/srd521/testdata/barbarian5_fast_movement.json")
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=41,max_hp=41,experience=2700 WHERE id=$1`, f.actor, string(raw))
	eng := f.featureEngine()
	logr := log.New(io.Discard)
	route := func(user uuid.UUID) http.Handler {
		owner := &handlers.CampaignHandlers{Queries: statedb.New(testPool), Logger: logr}
		ah := &handlers.ActionHandlers{Engine: eng, Queries: statedb.New(testPool), Logger: logr}
		ch := &handlers.CharacterHandlers{Queries: statedb.New(testPool), Pool: testPool, Logger: logr}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := owner.CampaignRoutes(r)
			x.Get("/rulings/scene", ah.RulingScene)
			x.Post("/rulings/swim-hour", handlers.AnyRulesWrite, ah.DeclareSwimHour)
			x.Get("/character/action-preview", ch.PreviewAction)
			x.Post("/action/confirm", handlers.AnyRulesWrite, ah.ConfirmAction)
		})
		return r
	}
	call := func(router http.Handler, method, path, body string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	owner := route(testUserID)
	var scene game.RulingScene
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/rulings/scene?actor_id="+f.actor.String(), "", 200)), &scene))
	yes, depth := true, 100
	d := game.SwimHourDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.SwimRevision, Depth: &depth, Air: &yes, Continuous: &yes, Check: "not-required"}
	b, err := json.Marshal(d)
	f.must(err)
	before := campaignSnapshot(t, f.campaign)
	call(route(uuid.New()), "POST", "/rulings/swim-hour", string(b), 404)
	call(owner, "POST", "/rulings/swim-hour", strings.TrimSuffix(string(b), "}")+`,"swim_speed":60}`, 422)
	call(owner, "POST", "/rulings/swim-hour", strings.Replace(string(b), scene.SwimRevision, "fake", 1), 409)
	if before != campaignSnapshot(t, f.campaign) {
		t.Fatal("mutation from refused declaration")
	}
	call(owner, "POST", "/rulings/swim-hour", string(b), 200)
	var p game.ActionPreview
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/character/action-preview?actor_id="+f.actor.String()+"&kind=deep-water-swim-hour", "", 200)), &p))
	if !p.Available {
		t.Fatal("actual HTTP preview", p)
	}
	req := f.request(&p, uuid.Nil)
	body, err := json.Marshal(req)
	f.must(err)
	call(owner, "POST", "/action/confirm", string(body), 200)
	call(owner, "POST", "/action/confirm", string(body), 200)
	if f.previewIntent(game.ActionIntent{Kind: srd521.DeepWaterSwimHour}).Available {
		t.Fatal("replay allowed another hour")
	}
}
