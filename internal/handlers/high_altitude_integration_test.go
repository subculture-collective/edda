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
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func altitudeTable(t *testing.T, feet int) (*featureTable, uuid.UUID, uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	f := newResourceTable(t, "barbarian", 4, 10)
	raw, err := os.ReadFile("../rules/srd521/testdata/barbarian5_fast_movement.json")
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=41,max_hp=41,experience=2700 WHERE id=$1`, f.actor, string(raw))
	var from, to uuid.UUID
	f.must(testPool.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&from))
	f.exec(`UPDATE locations SET player_known=true WHERE id=$1`, from)
	f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known)VALUES($1,'Altitude destination',true)RETURNING id`, f.campaign).Scan(&to))
	f.exec(`INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,bidirectional)VALUES($1,$2,$3,true)`, f.campaign, from, to)
	facts := fmt.Sprintf(`{"profile":"travel-route-v1","distance_feet":15840,"terrain":"grassland","good_road":true,"altitude_feet":%d}`, feet)
	e := f.featureEngine()
	_, err = e.DeclareRoute(ctx, f.campaign, testUserID, from, to, []byte(facts))
	f.must(err)
	_, err = e.DeclareTravelParty(ctx, f.campaign, testUserID, engine.TravelPartyDeclaration{Actor: f.actor, Location: from, Members: []uuid.UUID{f.actor}})
	f.must(err)
	return f, from, to
}
func altitudeDeclare(t *testing.T, f *featureTable, actor uuid.UUID, feet int, native bool) *game.AltitudeResidence {
	t.Helper()
	ctx := context.Background()
	e := f.featureEngine()
	scene, err := e.RulingScene(ctx, f.campaign, testUserID, actor)
	f.must(err)
	d := game.AltitudeDeclaration{Actor: actor, Location: *scene.Location, Revision: scene.AltitudeRevision, Feet: &feet, Native: &native}
	if _, err = e.DeclareAltitude(ctx, f.campaign, uuid.New(), d); err == nil {
		t.Fatal("foreign declaration")
	}
	r, err := e.DeclareAltitude(ctx, f.campaign, testUserID, d)
	f.must(err)
	if _, err = e.DeclareAltitude(ctx, f.campaign, testUserID, d); err == nil {
		t.Fatal("stale declaration")
	}
	return r
}
func TestIntegrationAltitudeResidence(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		feet          int
		native        bool
		before, after int
	}{{9999, false, 1, 1}, {10000, false, 2, 1}, {20000, false, 2, 1}, {20001, false, 2, 2}, {20001, true, 2, 1}} {
		t.Run(fmt.Sprintf("%d/%t", tc.feet, tc.native), func(t *testing.T) {
			f, from, to := altitudeTable(t, tc.feet)
			e := f.featureEngine()
			p := func() *game.ActionPreview {
				return f.previewIntent(game.ActionIntent{Kind: srd521.TravelHour, EntryID: "normal"})
			}
			if p().Available {
				t.Fatal("implicit altitude residence")
			}
			r0 := altitudeDeclare(t, f, f.actor, tc.feet, tc.native)
			if r0.Since != f.clock() {
				t.Fatal("backdated declaration")
			}
			_, _, _, err := db.AdvanceCampaignTime(ctx, testPool, f.campaign, 29*24, 0)
			f.must(err)
			scene, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
			f.must(err)
			if scene.AltitudeResidenceDays != 29 || scene.AltitudeAcclimated {
				t.Fatal("29 day scene", scene)
			}
			before := f.clock()
			req := f.request(p(), to)
			term, err := e.PreviewTravel(engine.WithActor(ctx, f.actor), f.campaign, "normal")
			f.must(err)
			if term.ExpectedRevision != req.ExpectedRevision {
				t.Fatal("TUI preview mismatch")
			}
			f.rollsBack(req, nil, [2]string{"session_logs", "INSERT"}, [2]string{"campaign_time", "UPDATE"})
			req, result := f.races(req)
			f.replays(req, result)
			r := receiptAs[srd521.TravelReceipt](t, result)
			if r.AltitudeMultiplier != tc.before || r.TimeAfter-r.TimeBefore != 3600 || f.clock() != before+3600 || r.DayBurdenAfter != tc.before*3600 || r.DayTravelAfter != 3600 {
				t.Fatalf("29 day burden %+v", r)
			}
			// Same explicitly certified route proves continuous residence across
			// its two endpoints, using no fabricated residence date.
			preserved, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
			f.must(err)
			if preserved.Altitude == nil || preserved.Altitude.ID != r0.ID || preserved.Altitude.Since != r0.Since || preserved.Altitude.Location != to {
				t.Fatal("lost continuous qualified route", preserved)
			}
			_, _, _, err = db.AdvanceCampaignTime(ctx, testPool, f.campaign, 22, 30)
			f.must(err)
			if tc.feet >= 10000 && tc.after == 1 && p().Available {
				t.Fatal("unsplit in-leg acclimation admitted")
			}
			_, _, _, err = db.AdvanceCampaignTime(ctx, testPool, f.campaign, 0, 30)
			f.must(err)
			scene, err = e.RulingScene(ctx, f.campaign, testUserID, f.actor)
			f.must(err)
			if scene.AltitudeResidenceDays != 30 || scene.AltitudeAcclimated != (tc.feet >= 10000 && tc.after == 1) {
				t.Fatal("30 day qualification", scene)
			}
			again := receiptAs[srd521.TravelReceipt](t, f.roll(f.request(p(), from)))
			if again.AltitudeMultiplier != tc.after || again.TimeAfter-again.TimeBefore != 3600 || again.DayBurdenAfter != tc.after*3600 {
				t.Fatal("30 day burden", again)
			}
			// An actual legacy position mutation away and back invalidates the
			// continuous proof rather than reviving its old same-location ID.
			f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, f.actor, to)
			f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, f.actor, from)
			scene, err = e.RulingScene(ctx, f.campaign, testUserID, f.actor)
			f.must(err)
			if scene.Altitude != nil || p().Available {
				t.Fatal("legacy movement revived residence")
			}
			r1 := altitudeDeclare(t, f, f.actor, tc.feet, tc.native)
			if r1.ID == r0.ID || r1.Since != f.clock() {
				t.Fatal("old residence restored")
			}
		})
	}
}
func TestIntegrationAltitudeWeightedBoundary(t *testing.T) {
	ctx := context.Background()
	f, from, to := altitudeTable(t, 10000)
	e := f.featureEngine()
	initial := altitudeDeclare(t, f, f.actor, 10000, false)
	p := func(entry string) *game.ActionPreview {
		return f.previewIntent(game.ActionIntent{Kind: srd521.TravelHour, EntryID: entry})
	}
	depart0 := f.clock()
	dest := to
	for i := 0; i < 4; i++ {
		r := receiptAs[srd521.TravelReceipt](t, f.roll(f.request(p("normal"), dest)))
		if r.DayTravelAfter != (i+1)*3600 || r.DayBurdenAfter != (i+1)*7200 || len(r.ExtendedSaves) != 0 {
			t.Fatal("double effective only", r)
		}
		if dest == to {
			dest = from
		} else {
			dest = to
		}
	}
	if f.clock()-depart0 != 4*3600 || p("normal").Available {
		t.Fatal("ordinary travel bypassed effective limit")
	}
	// Two due boundaries in a whole hour could require mid-leg interruption;
	// require two actual half-hour routes instead, and test the real ninth DC.
	if p("extended:normal").Available {
		t.Fatal("unsafe two-save leg accepted")
	}
	facts := []byte(`{"profile":"travel-route-v1","distance_feet":7920,"terrain":"grassland","good_road":true,"altitude_feet":10000}`)
	_, err := e.DeclareRoute(ctx, f.campaign, testUserID, from, to, facts)
	f.must(err)
	prev := p("extended:normal")
	if !prev.Available || !strings.Contains(fmt.Sprint(prev.Targets), "hour 9") {
		t.Fatal("weighted ninth boundary preview", prev)
	}
	req := f.request(prev, to)
	// Reruling the current elevation invalidates current preview even when
	// the same real continuous proof is retained.
	same := altitudeDeclare(t, f, f.actor, 10000, false)
	if same.ID != initial.ID {
		t.Fatal("same continuous fact lost")
	}
	if _, err = e.ConfirmAction(ctx, f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal("stale preview", err)
	}
	f.rollsBack(f.request(p("extended:normal"), to), []int{1}, [2]string{"session_logs", "INSERT"})
	req, result := f.races(f.request(p("extended:normal"), to), 1)
	f.replays(req, result)
	r := receiptAs[srd521.TravelReceipt](t, result)
	if r.TimeAfter-r.TimeBefore != 1800 || r.DayTravelAfter != 16200 || r.DayBurdenAfter != 32400 || len(r.ExtendedSaves) != 1 || r.ExtendedSaves[0].Hour != 9 || r.ExtendedSaves[0].DC != 11 || r.ExtendedSaves[0].Exhaustion == nil {
		t.Fatal("weighted ninth save", r)
	}
	var stats []byte
	f.must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	day, err := game.ReadTravelDay(stats)
	f.must(err)
	if day.Seconds != 16200 || day.AltitudeSeconds != 16200 || day.Validate() != nil {
		t.Fatal(day)
	}
	// Private residency provenance not leaked into generic character stats.
	if strings.Contains(f.characterBody(), "srd521_altitude_residence") {
		t.Fatal("private residence leaked")
	}
	// Repeat at tenth effective hour, actual prior Exhaustion applies.
	tenth := receiptAs[srd521.TravelReceipt](t, f.roll(f.request(p("extended:normal"), from), 20))
	if len(tenth.ExtendedSaves) != 1 || tenth.ExtendedSaves[0].Hour != 10 || tenth.ExtendedSaves[0].DC != 12 || tenth.ExtendedSaves[0].Check.Outcome != "success" {
		t.Fatal(tenth)
	}
	// Disallow omission of the real known high altitude even with a valid route.
	_, err = e.DeclareRoute(ctx, f.campaign, testUserID, from, to, []byte(`{"profile":"travel-route-v1","distance_feet":7920,"terrain":"grassland","good_road":true}`))
	f.must(err)
	if p("extended:normal").Available {
		t.Fatal("known altitude bypassed through omitted route field")
	}
	// Serialized declaration refuses player-provided historical start.
	scene, err := e.RulingScene(ctx, f.campaign, testUserID, f.actor)
	f.must(err)
	b, err := json.Marshal(scene.Altitude)
	f.must(err)
	if !strings.Contains(string(b), "since") {
		t.Fatal("authoritative provenance absent")
	}
}

func TestIntegrationAltitudeIndependentParty(t *testing.T) {
	ctx := context.Background()
	f, from, to := altitudeTable(t, 20001)
	e := f.featureEngine()
	var other, absent uuid.UUID
	for i, id := range []*uuid.UUID{&other, &absent} {
		f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id)SELECT campaign_id,user_id,$2,stats,hp,max_hp,experience,level,status,abilities,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor, fmt.Sprintf("Altitude member %d", i)).Scan(id))
	}
	current, err := game.ReadTravelParty(ctx, testPool, f.campaign, false)
	f.must(err)
	_, err = e.DeclareTravelParty(ctx, f.campaign, testUserID, engine.TravelPartyDeclaration{Actor: f.actor, Location: from, ExpectedRevision: current.Revision, Members: []uuid.UUID{f.actor, other}})
	f.must(err)
	altitudeDeclare(t, f, f.actor, 20001, true)
	p := func() *game.ActionPreview {
		return f.previewIntent(game.ActionIntent{Kind: srd521.TravelHour, EntryID: "normal"})
	}
	if p().Available {
		t.Fatal("unproven member admitted")
	}
	altitudeDeclare(t, f, other, 20001, false)
	_, _, _, err = db.AdvanceCampaignTime(ctx, testPool, f.campaign, 30*24, 0)
	f.must(err)
	r := receiptAs[srd521.TravelReceipt](t, f.roll(f.request(p(), to)))
	if r.AltitudeMultiplier != 1 || r.DayBurdenAfter != 3600 {
		t.Fatal("native owner", r)
	}
	for _, tc := range []struct {
		actor    uuid.UUID
		burden   int
		location uuid.UUID
	}{{other, 7200, to}, {absent, 0, from}} {
		var stats []byte
		var loc uuid.UUID
		f.must(testPool.QueryRow(ctx, `SELECT stats,current_location_id FROM player_characters WHERE id=$1`, tc.actor).Scan(&stats, &loc))
		d, err := game.ReadTravelDay(stats)
		f.must(err)
		if loc != tc.location || d.BurdenOn(f.clock()) != tc.burden {
			t.Fatal("independent burden/member position", tc, d, loc)
		}
	}
	// Other member identity and native fact do not appear in own result.
	b, err := json.Marshal(r)
	f.must(err)
	if strings.Contains(string(b), other.String()) || strings.Contains(string(b), "native") {
		t.Fatal("private member residency in receipt")
	}
}

func TestIntegrationAltitudeHTTP(t *testing.T) {
	f, from, to := altitudeTable(t, 10000)
	eng := f.featureEngine()
	logger := log.New(io.Discard)
	queries := statedb.New(testPool)
	router := func(user uuid.UUID) http.Handler {
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		owner := &handlers.CampaignHandlers{Queries: queries, Logger: logger}
		a := &handlers.ActionHandlers{Queries: queries, Logger: logger, Engine: eng}
		c := &handlers.CharacterHandlers{Queries: queries, Logger: logger, Pool: testPool}
		r.Route("/campaigns/{id}", func(r chi.Router) {
			x := owner.CampaignRoutes(r)
			x.Get("/rulings/scene", a.RulingScene)
			x.Post("/rulings/altitude", handlers.AnyRulesWrite, a.DeclareAltitude)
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
	feet, native := 10000, false
	d := game.AltitudeDeclaration{Actor: f.actor, Location: from, Revision: scene.AltitudeRevision, Feet: &feet, Native: &native}
	b, err := json.Marshal(d)
	f.must(err)
	before := campaignSnapshot(t, f.campaign)
	call(router(uuid.New()), "POST", "/rulings/altitude", string(b), 404)
	call(owner, "POST", "/rulings/altitude", strings.TrimSuffix(string(b), "}")+`,"since":0}`, 422)
	call(owner, "POST", "/rulings/altitude", strings.Replace(string(b), scene.AltitudeRevision, "fake", 1), 409)
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("refused ruling mutated")
	}
	call(owner, "POST", "/rulings/altitude", string(b), 200)
	var p game.ActionPreview
	f.must(json.Unmarshal([]byte(call(owner, "GET", "/character/action-preview?actor_id="+f.actor.String()+"&kind=travel-hour&entry_id=normal", "", 200)), &p))
	if !p.Available || !strings.Contains(fmt.Sprint(p.Targets), "2× actual time") {
		t.Fatal("HTTP weighted preview", p)
	}
	req := f.request(&p, to)
	raw, err := json.Marshal(req)
	f.must(err)
	result := call(owner, "POST", "/action/confirm", string(raw), 200)
	if !strings.Contains(result, "2 times actual travel duration") {
		t.Fatal("receipt absent", result)
	}
	call(owner, "POST", "/action/confirm", string(raw), 200)
}
