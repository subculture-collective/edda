//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func nutritionFixture(t *testing.T, size string) (*featureTable, uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=10,max_hp=10 WHERE id=$1`, f.actor, string(stats))
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,0) ON CONFLICT(campaign_id) DO NOTHING`, f.campaign)
	e := f.featureEngine()
	s, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	if s.Nutrition != nil {
		t.Fatal("unknown size qualified")
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}',to_jsonb($2::text)) WHERE id=$1`, f.actor, size)
	pack := f.item("Owned Explorer Pack", `{"srd521_id":"explorers-pack"}`, false)
	f.exec(`UPDATE items SET rarity='common' WHERE id=$1`, pack)
	result := f.act(srd521.ItemUse, pack.String()+":unpack", uuid.Nil)
	receipt := receiptAs[srd521.ItemReceipt](t, result)
	if receipt.RationStack == nil || receipt.RationStack.OwnerID != f.actor.String() || receipt.RationStack.Quantity != 10 {
		t.Fatal("actual ration stack missing", receipt)
	}
	ration, err := uuid.Parse(receipt.RationStack.ItemID)
	f.must(err)
	var fake uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) SELECT campaign_id,player_character_id,'Forged copied package',item_type,rarity,1,properties FROM items WHERE id=$1 RETURNING id`, ration).Scan(&fake))
	s, err = e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	if s.Nutrition == nil || len(s.Nutrition.Rations) != 1 || s.Nutrition.Rations[0].ID != ration || s.Nutrition.Rations[0].Quantity != 10 {
		t.Fatalf("actual day package choices %+v", s.Nutrition)
	}
	return f, ration, fake
}

func TestIntegrationMalnutrition(t *testing.T) {
	ctx := context.Background()
	f, ration, fake := nutritionFixture(t, "medium")
	e := f.featureEngine()
	scene := func() *game.RulingScene {
		s, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
		f.must(err)
		if s.Nutrition == nil {
			t.Fatal("nutrition plan unavailable", s)
		}
		return s
	}
	declaration := func(n int) game.NutritionDeclaration {
		s := scene()
		yes := true
		d := game.NutritionDeclaration{Actor: f.actor, Location: *s.Location, Revision: s.Nutrition.Revision, Quarters: &n, WholeDay: &yes}
		if n > 0 {
			d.Item = &ration
		}
		if n > 0 && n < 4 {
			d.Discard = &yes
		}
		return d
	}
	refuse := func(d game.NutritionDeclaration) {
		t.Helper()
		before := campaignSnapshot(t, f.campaign)
		if _, err := e.DeclareNutritionDay(ctx, f.campaign, testUserID, d); err == nil {
			t.Fatal("unexpected nutrition declaration success", d)
		}
		if campaignSnapshot(t, f.campaign) != before {
			t.Fatal("declined nutrition mutated")
		}
	}
	settle := func(d game.NutritionDeclaration, faces ...int) *game.NutritionReceipt {
		t.Helper()
		f.faces.faces = slices.Clone(faces)
		f.faces.calls = 0
		r, err := e.DeclareNutritionDay(ctx, f.campaign, testUserID, d)
		f.must(err)
		if f.faces.calls != len(faces) {
			t.Fatalf("closure rolled %d, wanted %d: %+v", f.faces.calls, len(faces), r)
		}
		before := campaignSnapshot(t, f.campaign)
		f.faces.faces = nil
		f.faces.calls = 0
		again, err := e.DeclareNutritionDay(ctx, f.campaign, testUserID, d)
		f.must(err)
		if f.faces.calls != 0 || !jsonEqual(t, r, again) || campaignSnapshot(t, f.campaign) != before {
			t.Fatal("same exact food declaration not replayed")
		}
		return r
	}
	level := func() srd521.Exhaustion {
		var raw []byte
		f.must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&raw))
		v, err := srd521.DecodeExhaustion(raw)
		f.must(err)
		return v
	}
	before := campaignSnapshot(t, f.campaign)
	d := declaration(2)
	if _, err := e.DeclareNutritionDay(ctx, f.campaign, uuid.New(), d); err == nil {
		t.Fatal("foreign owner")
	}
	refused := d
	refused.Item = &fake
	refuse(refused)
	refused = d
	refused.Discard = nil
	refuse(refused)
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("refusal mutated")
	}
	for _, stage := range [][2]string{{"items", "UPDATE"}, {"player_characters", "UPDATE"}, {"session_logs", "INSERT"}, {"campaign_time", "UPDATE"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		refuse(d)
		restore()
	}
	// A same-day conflicting closure cannot advance twice.
	zero := d
	n := 0
	zero.Quarters = &n
	zero.Item = nil
	zero.Discard = nil
	var wg sync.WaitGroup
	results := make(chan error, 2)
	// Both clients retry the same exact operation, so both get one saved receipt.
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := e.DeclareNutritionDay(ctx, f.campaign, testUserID, d)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !errors.Is(err, engine.ErrTurnInProgress) {
			f.must(err)
		}
	}
	if wins == 0 {
		t.Fatal("no racing closure committed")
	}
	r, err := e.DeclareNutritionDay(ctx, f.campaign, testUserID, d)
	f.must(err)
	if r.Day != 1 || r.Quarters != 2 || r.Check != nil || r.Exhaustion != nil || r.Discarded != 2 || r.TimeBefore != 28800 || r.TimeAfter != 86400 || f.number(`SELECT quantity FROM items WHERE id=$1`, ration) != 9 {
		t.Fatal("exact half", r)
	}
	refuse(zero)
	before = campaignSnapshot(t, f.campaign)
	if _, err := testPool.Exec(ctx, `UPDATE campaign_time SET day=day+1 WHERE campaign_id=$1`, f.campaign); err == nil {
		t.Fatal("raw calendar skipped active tracked food")
	}
	if _, err := testPool.Exec(ctx, `DELETE FROM campaign_time WHERE campaign_id=$1`, f.campaign); err == nil {
		t.Fatal("reset discarded active food chronology")
	}
	if before != campaignSnapshot(t, f.campaign) {
		t.Fatal("guard changed campaign")
	}
	// A normal in-day action is still allowed, but a completed Long Rest crossing
	// unresolved midnight is atomically refused by the actual shared clock writer.
	f.exec(`UPDATE campaign_time SET hour=20 WHERE campaign_id=$1`, f.campaign)
	rest := f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil)
	before = campaignSnapshot(t, f.campaign)
	if _, err := e.ConfirmAction(ctx, f.campaign, rest); err == nil {
		t.Fatal("ordinary rest crossed unresolved food day")
	}
	if before != campaignSnapshot(t, f.campaign) {
		t.Fatal("blocked rest partially committed")
	}
	// Current day's quarter portion fails at total 9 and resets the zero streak.
	saveModifier := func() int {
		mod, _, err := srd521.CheckModifier(f.sheet(), srd521.Check{Kind: srd521.SavingThrow, Ability: "constitution"})
		f.must(err)
		return mod.Value
	}
	mod := saveModifier()
	r = settle(declaration(1), 9-mod)
	if r.Check == nil || r.Check.Total != 9 || r.Check.Outcome != "failure" || r.Exhaustion == nil || r.ZeroStreak != 0 {
		t.Fatal("below half failure", r)
	}
	if v := level(); len(v.Levels) != 1 || !v.Levels[0].NonRemovable || v.Levels[0].Source != srd521.MalnutritionSource {
		t.Fatal("source not nonremovable", v)
	}
	// Half or a successful low-intake save does not unlock existing malnutrition.
	mod = saveModifier()
	r = settle(declaration(1), 10-mod)
	if r.Check == nil || r.Check.Total != 10 || r.Check.Outcome != "success" || r.Exhaustion != nil || len(r.Unlocked) != 0 {
		t.Fatal("below half success", r)
	}
	for streak := 1; streak <= 6; streak++ {
		r = settle(declaration(0))
		if r.ZeroStreak != streak || r.Check != nil || (r.Exhaustion != nil) != (streak >= 5) {
			t.Fatalf("zero food day %d: %+v", streak, r)
		}
	}
	if v := level(); len(v.Levels) != 3 {
		t.Fatal("zero-day exhaustion", v)
	}
	// Independent nonremovable level from a different actual trusted owner.
	tx, err := testPool.Begin(ctx)
	f.must(err)
	now, err := game.NutritionClock(ctx, tx, f.campaign, false)
	f.must(err)
	_, err = engine.GainExhaustion(ctx, tx, f.campaign, f.actor, nil, srd521.ExhaustionLevel{ID: "other-food-test", Source: "srd-5.2.1:content/rules-glossary/dehydration", NonRemovable: true}, now)
	f.must(err)
	f.must(tx.Commit(ctx))
	// Before a full day of food, even a completed Long Rest cannot remove them.
	f.act(srd521.LongRest, "", uuid.Nil)
	if level().Level() != 4 {
		t.Fatal("ordinary recovery removed blocked levels")
	}
	r = settle(declaration(4))
	if len(r.Unlocked) != 3 || r.Exhaustion != nil || r.Check != nil || level().Level() != 4 {
		t.Fatal("full ration did not merely unlock source", r, level())
	}
	v := level()
	if !v.Levels[3].NonRemovable || v.Levels[3].Source == srd521.MalnutritionSource {
		t.Fatal("unrelated source unlocked")
	}
	for _, l := range v.Levels[:3] {
		if l.NonRemovable {
			t.Fatal("malnutrition not unlocked")
		}
	}
	// A completed Long Rest is the actual recovery event; it removes one now.
	f.act(srd521.LongRest, "", uuid.Nil)
	if level().Level() != 3 {
		t.Fatal("completed rest did not remove one eligible level", level())
	}
	if strings.Contains(f.characterBody(), game.NutritionKey) {
		t.Fatal("private food history disclosed")
	}
	var leaked bool
	f.must(testPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND tool_calls->0->>'Tool'=$2 AND (tool_calls::text LIKE '%ration_id%' OR tool_calls::text LIKE '%portion_quarters%' OR tool_calls::text LIKE '%check%'))`, f.campaign, game.NutritionTool).Scan(&leaked))
	if leaked {
		t.Fatal("private food details leaked")
	}
}

func TestIntegrationMalnutritionHTTP(t *testing.T) {
	f, ration, _ := nutritionFixture(t, "small")
	e := f.featureEngine()
	queries := statedb.New(testPool)
	logger := log.New(io.Discard)
	router := func(user uuid.UUID) http.Handler {
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		c := &handlers.CampaignHandlers{Queries: queries, Logger: logger}
		a := &handlers.ActionHandlers{Queries: queries, Logger: logger, Engine: e}
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := c.CampaignRoutes(r)
			x.Get("/rulings/scene", a.RulingScene)
			x.Post("/rulings/nutrition-day", handlers.AnyRulesWrite, a.DeclareNutritionDay)
		})
		return r
	}
	call := func(h http.Handler, method, path, body string, want int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	owner := router(testUserID)
	var s game.RulingScene
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/rulings/scene?actor_id="+f.actor.String(), "", 200)), &s))
	yes := true
	n := 2
	d := game.NutritionDeclaration{Actor: f.actor, Location: *s.Location, Revision: s.Nutrition.Revision, Quarters: &n, WholeDay: &yes, Discard: &yes, Item: &ration}
	raw, err := json.Marshal(d)
	f.must(err)
	before := campaignSnapshot(t, f.campaign)
	call(router(uuid.New()), "POST", "/rulings/nutrition-day", string(raw), 404)
	call(owner, "POST", "/rulings/nutrition-day", strings.TrimSuffix(string(raw), "}")+`,"dc":0}`, 422)
	call(owner, "POST", "/rulings/nutrition-day", strings.Replace(string(raw), d.Revision, "stale", 1), 409)
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("HTTP refused but mutated")
	}
	first := call(owner, "POST", "/rulings/nutrition-day", string(raw), 200)
	before = campaignSnapshot(t, f.campaign)
	again := call(owner, "POST", "/rulings/nutrition-day", string(raw), 200)
	if first != again || before != campaignSnapshot(t, f.campaign) {
		t.Fatal("HTTP replay failed")
	}
	_, err = testPool.Exec(context.Background(), `DELETE FROM campaigns WHERE id=$1`, f.campaign)
	f.must(err)
}

func TestIntegrationTravelPreviewRequiresTrackedNutritionClosure(t *testing.T) {
	for _, tracked := range []string{"food", "water"} {
		t.Run(tracked, func(t *testing.T) {
			ctx := context.Background()
			f, _, _ := nutritionFixture(t, "medium")
			e := f.featureEngine()
			closeDay := func() {
				s, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
				f.must(err)
				if s.Nutrition == nil || s.Location == nil {
					t.Fatal("owner's daily food declaration unavailable")
				}
				none, yes := 0, true
				d := game.NutritionDeclaration{Actor: f.actor, Location: *s.Location, Revision: s.Nutrition.Revision, WholeDay: &yes}
				if tracked == "water" {
					if len(s.Nutrition.Waterskins) != 1 {
						t.Fatal("known actual waterskin missing")
					}
					skin, pints := s.Nutrition.Waterskins[0].ID, 8
					d.Water = &game.WaterDeclaration{Pints: &pints, Source: "Known potable spring", Available: 8, Waterskin: &skin, Fills: []int{4, 4}, Empty: &yes}
				} else {
					d.Quarters = &none
				}
				_, err = e.DeclareNutritionDay(ctx, f.campaign, testUserID, d)
				f.must(err)
			}
			var from, to uuid.UUID
			f.must(testPool.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&from))
			f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known) VALUES($1,'Known overnight trail',true) RETURNING id`, f.campaign).Scan(&to))
			f.exec(`INSERT INTO location_connections(from_location_id,to_location_id,campaign_id,bidirectional) VALUES($1,$2,$3,true)`, from, to, f.campaign)
			_, err := e.DeclareRoute(ctx, f.campaign, testUserID, from, to, []byte(`{"profile":"travel-route-v1","distance_feet":7920,"terrain":"forest","good_road":false}`))
			f.must(err)
			intent := game.ActionIntent{Kind: srd521.TravelHour, EntryID: srd521.PaceNormal}
			f.exec(`UPDATE campaign_time SET hour=23,minute=30 WHERE campaign_id=$1`, f.campaign)
			if p := f.previewIntent(intent); !p.Available {
				t.Fatalf("untracked midnight route should remain available: %s", p.Reason)
			}
			closeDay()

			// Establish an actual in-day UPDATE-via-INSERT-ON-CONFLICT success
			// with the current day's preceding food or water receipt in place.
			var dayTrip uuid.UUID
			f.exec(`UPDATE locations SET player_known=true WHERE id=$1 AND campaign_id=$2`, from, f.campaign)
			f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known) VALUES($1,'Known in-day trail',true) RETURNING id`, f.campaign).Scan(&dayTrip))
			f.exec(`INSERT INTO location_connections(from_location_id,to_location_id,campaign_id,bidirectional) VALUES($1,$2,$3,true)`, from, dayTrip, f.campaign)
			_, err = e.DeclareRoute(ctx, f.campaign, testUserID, from, dayTrip, []byte(`{"profile":"travel-route-v1","distance_feet":7920,"terrain":"forest","good_road":false}`))
			f.must(err)
			f.exec(`UPDATE campaign_time SET hour=21,minute=0 WHERE campaign_id=$1`, f.campaign)
			f.roll(f.request(f.previewIntent(intent), dayTrip))
			f.roll(f.request(f.previewIntent(intent), from))
			now, err := game.ReadSpellClock(ctx, testPool, f.campaign)
			f.must(err)
			if now != 86400+22*3600 {
				t.Fatalf("same-day confirmed return did not advance the clock: %d", now)
			}
			f.exec(`DELETE FROM location_connections WHERE campaign_id=$1 AND to_location_id=$2`, f.campaign, dayTrip)

			f.exec(`UPDATE campaign_time SET hour=23,minute=29 WHERE campaign_id=$1`, f.campaign)
			if p := f.previewIntent(intent); !p.Available {
				t.Fatalf("in-day known route should remain available: %s", p.Reason)
			}
			f.exec(`UPDATE campaign_time SET hour=23,minute=30 WHERE campaign_id=$1`, f.campaign)
			var forage uuid.UUID
			f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known) VALUES($1,'Known overflowing forage',true) RETURNING id`, f.campaign).Scan(&forage))
			f.exec(`INSERT INTO location_connections(from_location_id,to_location_id,campaign_id,bidirectional) VALUES($1,$2,$3,true)`, from, forage, f.campaign)
			_, err = e.DeclareRoute(ctx, f.campaign, testUserID, from, forage, []byte(`{"profile":"travel-route-v1","distance_feet":7920,"terrain":"forest","good_road":false,"forest_check":"foraging","forage_rations":1000}`))
			f.must(err)
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent)
			if p.Available {
				_, err = e.ConfirmAction(ctx, f.campaign, f.request(p, to))
				if err == nil || !strings.Contains(err.Error(), "tracked daily "+tracked+" intake") {
					t.Fatalf("expected canonical clock refusal, got %v", err)
				}
				if before != campaignSnapshot(t, f.campaign) {
					t.Fatal("baseline clock guard failed to roll back")
				}
				t.Fatalf("preview advertised travel that the tracked-day clock guard rejects: %v", err)
			}
			reasons := map[uuid.UUID]string{}
			for _, target := range p.Targets {
				reasons[target.ID] = target.UnavailableReason
			}
			if len(p.Targets) != 2 || !strings.Contains(reasons[to], "settle the tracked day") ||
				reasons[forage] == "" || strings.Contains(reasons[forage], "settle the tracked day") {
				t.Fatalf("expected the generic warning only on the otherwise viable route: %+v", p)
			}
			if before != campaignSnapshot(t, f.campaign) {
				t.Fatal("preview changed state")
			}
			ok, err := game.ReadConfirmedTravelVisit(ctx, testPool, f.campaign, f.actor, testUserID, to)
			f.must(err)
			if ok {
				t.Fatal("unconfirmed travel recorded arrival")
			}
			closeDay()
			p = f.previewIntent(intent)
			if !p.Available {
				t.Fatalf("known route should reopen after settlement: %s", p.Reason)
			}
			f.roll(f.request(p, to))
			ok, err = game.ReadConfirmedTravelVisit(ctx, testPool, f.campaign, f.actor, testUserID, to)
			f.must(err)
			if !ok {
				t.Fatal("confirmed travel visit missing")
			}
		})
	}
}
