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
	"strings"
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

func suffocationTable(t *testing.T, con int, prior bool) *featureTable {
	t.Helper()
	ctx := context.Background()
	f := newResourceTable(t, "paladin", 5, 16)
	f.openFoe()
	if con == 8 {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,constitution}','8'::jsonb),hp=29,max_hp=29 WHERE id=$1`, f.actor)
	}
	if prior {
		f.entitlePaladinCasting(srd521.DetectMagicID)
		f.roll(f.request(f.cast(srd521.DetectMagicID, 1), f.actor))
		tx, err := testPool.Begin(ctx)
		f.must(err)
		defer tx.Rollback(ctx)
		gained, err := engine.GainExhaustion(ctx, tx, f.campaign, f.actor, nil, srd521.ExhaustionLevel{ID: "prior-travel-fatigue", Source: "srd-5.2.1:content/gameplay-toolbox/extended-travel"}, f.clock())
		f.must(err)
		if gained.After != 1 {
			t.Fatal("prior real exhaustion owner", gained)
		}
		f.must(tx.Commit(ctx))
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	return f
}
func airState(t *testing.T, f *featureTable) (*game.Suffocation, srd521.Exhaustion) {
	t.Helper()
	var stats []byte
	f.must(testPool.QueryRow(context.Background(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	state, err := game.ReadSuffocation(stats)
	f.must(err)
	x, err := srd521.DecodeExhaustion(stats)
	f.must(err)
	return state, x
}
func airRuling(t *testing.T, f *featureTable, mode string) *srd521.SuffocationReceipt {
	t.Helper()
	ctx := context.Background()
	e := f.featureEngine()
	scene, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	d := game.AirDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.AirRevision, Mode: mode}
	if _, err = e.DeclareAir(ctx, f.campaign, uuid.New(), d); err == nil {
		t.Fatal("foreign owner")
	}
	r, err := e.DeclareAir(ctx, f.campaign, testUserID, d)
	f.must(err)
	if _, err = e.DeclareAir(ctx, f.campaign, testUserID, d); err == nil {
		t.Fatal("stale ruling")
	}
	return r
}
func airTicks(t *testing.T, r *engine.TurnResult) []srd521.SuffocationReceipt {
	var p struct {
		Ticks []srd521.SuffocationReceipt `json:"suffocation_ticks"`
	}
	if err := json.Unmarshal(r.AppliedToolCalls[0].Result, &p); err != nil {
		t.Fatal(err)
	}
	return p.Ticks
}
func TestIntegrationSuffocationBreath(t *testing.T) {
	for _, tc := range []struct{ con, limit int }{{8, 30}, {14, 180}} {
		t.Run(fmt.Sprint(tc.con), func(t *testing.T) {
			f := suffocationTable(t, tc.con, false)
			ctx := context.Background()
			e := f.featureEngine()
			// No invented airlessness before GM adjudication.
			ordinary := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
			if len(airTicks(t, ordinary)) != 0 {
				t.Fatal("implicit air exposure")
			}
			start := f.clock()
			first := airRuling(t, f, srd521.AirlessMode)
			if first.BreathSeconds != tc.limit || first.Remaining != tc.limit || first.At != start {
				t.Fatal("actual Con-derived breath limit", first)
			}
			for i := 0; i < tc.limit/6; i++ {
				p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn})
				if !strings.Contains(strings.Join(p.Options, " "), "Holding breath") {
					t.Fatal("missing honest preview", p)
				}
				result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
				ticks := airTicks(t, result)
				if len(ticks) != 1 || ticks[0].Exhaustion != nil || ticks[0].Remaining != tc.limit-6*i || ticks[0].At != start+6*i {
					t.Fatalf("unexpected gain before deadline %+v", ticks)
				}
			}
			if f.clock() != start+tc.limit {
				t.Fatal("actual round clock")
			}
			state, x := airState(t, f)
			if state == nil || x.Level() != 0 {
				t.Fatal("premature Exhaustion")
			}
			// Repeating an airless declaration at the threshold never resets it.
			same := airRuling(t, f, srd521.AirlessMode)
			if same.ID != first.ID || same.Remaining != 0 {
				t.Fatal("renewed breath exploit", same)
			}
			p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn})
			if !strings.Contains(strings.Join(p.Options, " "), "gain one Exhaustion") {
				t.Fatal("missing due preview", p)
			}
			req := f.request(p, uuid.Nil)
			f.rollsBack(req, []int{1}, [2]string{"session_logs", "INSERT"}, [2]string{"campaign_time", "UPDATE"})
			req, result := f.races(req, 1)
			f.replays(req, result)
			ticks := airTicks(t, result)
			if len(ticks) != 1 || ticks[0].At != start+tc.limit || ticks[0].Exhaustion == nil || ticks[0].Exhaustion.After != 1 {
				t.Fatal("first due own end", ticks)
			}
			move := f.act(combat.EncounterMove, "", uuid.Nil)
			if len(airTicks(t, move)) != 0 {
				t.Fatal("ordinary action duplicated suffocation")
			}
			_, x = airState(t, f)
			if x.Level() != 1 || f.encounter().Budget.Movement != f.encounter().BaseSpeed()-5 {
				t.Fatal("real Exhaustion or movement projection")
			}
			scene, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
			f.must(err)
			if !scene.AirRecoveryAvailable {
				t.Fatal("known undashed movement recovery unavailable")
			}
			next := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
			second := airTicks(t, next)
			if len(second) != 1 || second[0].Exhaustion.After != 2 || second[0].Exhaustion.Gained.ID == ticks[0].Exhaustion.Gained.ID {
				t.Fatal("second actual end", second)
			}
			f.act(combat.EncounterMove, "", uuid.Nil)
			recovered := airRuling(t, f, srd521.BreathingMode)
			if recovered.Exhaustion == nil || len(recovered.Exhaustion.Removed) != 2 || recovered.Exhaustion.After != 0 || f.encounter().Budget.Movement != f.encounter().BaseSpeed()-5 || f.playerActor().Exhaustion != 0 {
				t.Fatal("source-specific recovery", recovered)
			}
			if s, x := airState(t, f); s != nil || x.Level() != 0 {
				t.Fatal("air recovery not persisted")
			}
		})
	}
}
func TestIntegrationSuffocationChokingAndDeath(t *testing.T) {
	f := suffocationTable(t, 14, true)
	ctx := context.Background()
	e := f.featureEngine()
	first := airRuling(t, f, srd521.ChokingMode)
	if first.Remaining != 0 || first.BreathSeconds != 180 {
		t.Fatal("choking incorrectly waited", first)
	}
	scene, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	if _, err = e.DeclareAir(ctx, f.campaign, testUserID, game.AirDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.AirRevision, Mode: srd521.AirlessMode}); err == nil {
		t.Fatal("choking reset")
	}
	for i := 0; i < 2; i++ {
		ticks := airTicks(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 1))
		if len(ticks) != 1 || ticks[0].Exhaustion.After != i+2 {
			t.Fatal("instant choking own end", ticks)
		}
	}
	f.act(combat.EncounterDash, "", uuid.Nil)
	scene, err = e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	if scene.AirRecoveryAvailable {
		t.Fatal("unknown spent Dash accounting")
	}
	if _, err = e.DeclareAir(ctx, f.campaign, testUserID, game.AirDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.AirRevision, Mode: srd521.BreathingMode}); err == nil {
		t.Fatal("ambiguous Dash movement refilled")
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	scene, err = e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	d := game.AirDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.AirRevision, Mode: srd521.BreathingMode}
	before := campaignSnapshot(t, f.campaign)
	restore := rejectWrite(t, "session_logs", "INSERT")
	_, failed := e.DeclareAir(ctx, f.campaign, testUserID, d)
	restore()
	if failed == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("breathing recovery partially committed", failed)
	}
	restored := airRuling(t, f, srd521.BreathingMode)
	if restored.Exhaustion.Before != 4 || restored.Exhaustion.After != 1 || len(restored.Exhaustion.Removed) != 3 || f.playerActor().Exhaustion != 1 || f.encounter().Budget.Movement != 25 {
		t.Fatal("wrong source recovery", restored)
	}
	if s, x := airState(t, f); s != nil || x.Level() != 1 || x.Levels[0].ID != "prior-travel-fatigue" {
		t.Fatal("unrelated fatigue removed", s, x)
	}
	if f.sheet().Concentration == nil {
		t.Fatal("actual fatal-concentration fixture not live")
	}
	airRuling(t, f, srd521.ChokingMode)
	for level := 2; level <= 6; level++ {
		var faces []int
		if level < 6 {
			faces = []int{1}
		}
		result := f.act(combat.EncounterEndTurn, "", uuid.Nil, faces...)
		ticks := airTicks(t, result)
		if len(ticks) != 1 || ticks[0].Exhaustion.After != level || ticks[0].Exhaustion.Died != (level == 6) {
			t.Fatal("exact fatal boundary", ticks)
		}
	}
	var stats []byte
	f.must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	death, err := srd521.DecodeDeathSaves(stats)
	f.must(err)
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	f.must(json.Unmarshal(stats, &env))
	if env.Build.Casting == nil || env.Build.Casting.Concentration != nil {
		t.Fatal("fatal exhaustion kept real concentration")
	}
	if !death.Dead || f.hp() != 0 || f.encounter().Status == "active" {
		t.Fatal("actual death not persisted")
	}
	scene, err = e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	if scene.AirRevision != "" {
		t.Fatal("dead creature allowed recovery")
	}
	if f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}).Available {
		t.Fatal("dead creature can act")
	}
}

func TestIntegrationSuffocationHTTP(t *testing.T) {
	f := suffocationTable(t, 8, false)
	e := f.featureEngine()
	queries := statedb.New(testPool)
	logger := log.New(io.Discard)
	router := func(user uuid.UUID) http.Handler {
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		owner := &handlers.CampaignHandlers{Queries: queries, Logger: logger}
		a := &handlers.ActionHandlers{Queries: queries, Logger: logger, Engine: e}
		c := &handlers.CharacterHandlers{Queries: queries, Logger: logger, Pool: testPool}
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := owner.CampaignRoutes(r)
			x.Get("/rulings/scene", a.RulingScene)
			x.Post("/rulings/air", handlers.AnyRulesWrite, a.DeclareAir)
			x.Get("/character/action-preview", c.PreviewAction)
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
	var scene game.RulingScene
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/rulings/scene?actor_id="+f.actor.String(), "", 200)), &scene))
	d := game.AirDeclaration{Actor: f.actor, Location: *scene.Location, Revision: scene.AirRevision, Mode: srd521.AirlessMode}
	raw, err := json.Marshal(d)
	f.must(err)
	before := campaignSnapshot(t, f.campaign)
	call(router(uuid.New()), "POST", "/rulings/air", string(raw), 404)
	call(owner, "POST", "/rulings/air", strings.TrimSuffix(string(raw), "}")+`,"seconds":0}`, 422)
	call(owner, "POST", "/rulings/air", strings.Replace(string(raw), scene.AirRevision, "invented", 1), 409)
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("refusal mutated")
	}
	call(owner, "POST", "/rulings/air", string(raw), 200)
	if strings.Contains(f.characterBody(), "srd521_suffocation") {
		t.Fatal("raw private status exposed")
	}
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/rulings/scene?actor_id="+f.actor.String(), "", 200)), &scene))
	if scene.Air == nil || scene.Air.BreathSeconds != 30 || !scene.AirRecoveryAvailable {
		t.Fatal("private actual status missing")
	}
	var p game.ActionPreview
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/character/action-preview?actor_id="+f.actor.String()+"&kind=combat-end-turn", "", 200)), &p))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Holding breath: 30") {
		t.Fatal("HTTP preview", p)
	}
	req := f.request(&p, uuid.Nil)
	b, err := json.Marshal(req)
	f.must(err)
	f.faces.faces = []int{1}
	f.faces.calls = 0
	call(owner, "POST", "/action/confirm", string(b), 200)
	call(owner, "POST", "/action/confirm", string(b), 200)
	if f.faces.calls != 1 {
		t.Fatal("HTTP replay rolled twice")
	}
	if _, err = e.DeclareAir(context.Background(), f.campaign, testUserID, d); !errors.Is(err, engine.ErrRulingNotFound) && err == nil {
		t.Fatal("old revision accepted")
	}
}
