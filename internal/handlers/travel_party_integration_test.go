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
	"reflect"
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

func TestIntegrationTravelParty(t *testing.T) {
	ctx := context.Background()
	f := newResourceTable(t, "barbarian", 4, 10)
	// The existing isolated Barbarian pre-transition fixture actually derives
	// 30 feet; ordinary Ranger 5 deliberately has no declared sheet Speed.
	raw, err := os.ReadFile("../rules/srd521/testdata/barbarian5_fast_movement.json")
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=41,max_hp=41,experience=2700 WHERE id=$1`, f.actor, string(raw))
	var gate, wood, peak uuid.UUID
	f.must(testPool.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&gate))
	for i, dest := range []*uuid.UUID{&wood, &peak} {
		f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known) VALUES($1,$2,true) RETURNING id`, f.campaign, fmt.Sprintf("Destination %d", i)).Scan(dest))
		terrain := "forest"
		if i == 1 {
			terrain = "mountain"
		}
		facts := fmt.Sprintf(`{"profile":"travel-route-v1","distance_feet":5280,"terrain":%q,"good_road":true}`, terrain)
		f.exec(`INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,bidirectional,srd521_route) VALUES($1,$2,$3,true,$4)`, f.campaign, gate, *dest, facts)
	}
	clone := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,experience,level,status,abilities,current_location_id) SELECT campaign_id,user_id,$2,stats,hp,max_hp,experience,level,status,abilities,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor, name).Scan(&id))
		return id
	}
	traveller, absent := clone("Traveller"), clone("Absentee")
	setExhaustion := func(id uuid.UUID, n int) {
		x := srd521.Exhaustion{}
		for i := 0; i < n; i++ {
			var err error
			x, _, err = srd521.GainExhaustion(x, srd521.ExhaustionLevel{ID: fmt.Sprintf("gain-%d", i), Source: "srd-5.2.1:fixture/travel"}, false)
			f.must(err)
		}
		raw, err := json.Marshal(x)
		f.must(err)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_exhaustion}',$2::jsonb),updated_at=clock_timestamp() WHERE id=$1`, id, raw)
	}
	setExhaustion(traveller, 3)
	// Any roster member whose actual base Speed is absent must fail closed.
	unsupported, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	unsupportedStats, err := unsupported.Stats()
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=10,max_hp=10,level=1,experience=0 WHERE id=$1`, absent, string(unsupportedStats))
	for _, id := range []uuid.UUID{f.actor, traveller} {
		c, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, id, testUserID, false)
		f.must(err)
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		f.must(err)
		if sheet.Speed == nil || sheet.WalkingSpeed() != 30 {
			t.Fatal("fixture must derive normal Speed")
		}
		f.must(game.ApplyRangerSpellEffects(ctx, testPool, c.ID, id, 28800, sheet))
		if sheet.WalkingSpeed() != 30 || sheet.FlySpeed != 0 {
			t.Fatal("fixture has transient speed")
		}
	}
	e := f.featureEngine()
	d := engine.TravelPartyDeclaration{Actor: f.actor, Location: gate, Members: []uuid.UUID{f.actor, traveller}}
	if _, err := e.DeclareTravelParty(ctx, f.campaign, uuid.New(), d); err == nil {
		t.Fatal("foreign owner enrolled")
	}
	bad := d
	bad.Members = []uuid.UUID{f.actor, uuid.New()}
	if _, err := e.DeclareTravelParty(ctx, f.campaign, testUserID, bad); err == nil {
		t.Fatal("foreign actor enrolled")
	}
	bad.Members = []uuid.UUID{f.actor, absent}
	if _, err := e.DeclareTravelParty(ctx, f.campaign, testUserID, bad); err == nil {
		t.Fatal("unknown Speed enrolled")
	}
	call := func(owner uuid.UUID, body []byte) *httptest.ResponseRecorder {
		logger := log.New(io.Discard)
		queries := statedb.New(testPool)
		campaignHandler := &handlers.CampaignHandlers{Queries: queries, Logger: logger}
		actionHandler := &handlers.ActionHandlers{Engine: e, Queries: queries, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(owner).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			campaignHandler.CampaignRoutes(r).Post("/rulings/travel-party", handlers.AnyRulesWrite, actionHandler.DeclareTravelParty)
		})
		req := httptest.NewRequest(http.MethodPost, "/campaigns/"+f.campaign.String()+"/rulings/travel-party", strings.NewReader(string(body)))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	body, err := json.Marshal(d)
	f.must(err)
	if res := call(uuid.New(), body); res.Code < 400 {
		t.Fatal("foreign HTTP enrollment")
	}
	forged := append([]byte{}, body[:len(body)-1]...)
	forged = append(forged, []byte(`,"current_speed":30}`)...)
	if res := call(testUserID, forged); res.Code != 422 {
		t.Fatalf("forged speed HTTP accepted: %d %s", res.Code, res.Body.String())
	}
	res := call(testUserID, body)
	if res.Code != 200 {
		t.Fatalf("owner party declaration: %d %s", res.Code, res.Body.String())
	}
	p := &game.TravelParty{}
	f.must(json.Unmarshal(res.Body.Bytes(), p))
	if p.Revision == uuid.Nil || !reflect.DeepEqual(p.Members, d.Members) {
		t.Fatalf("party %+v", p)
	}
	if _, err := e.DeclareTravelParty(ctx, f.campaign, testUserID, d); err == nil {
		t.Fatal("stale revision accepted")
	}
	preview := func(id uuid.UUID, pace string) *game.ActionPreview {
		c, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, id, testUserID, false)
		f.must(err)
		prepared, err := game.PrepareStoredAction(ctx, testPool, c, pc, game.ActionIntent{ActorID: id, Kind: srd521.TravelHour, EntryID: pace}, false)
		f.must(err)
		return prepared.Preview
	}
	available := func(p *game.ActionPreview, id uuid.UUID) bool {
		for _, target := range p.Targets {
			if target.ID == id {
				return target.UnavailableReason == ""
			}
		}
		return false
	}
	for _, pace := range []string{srd521.PaceNormal, srd521.PaceFast} {
		q := preview(f.actor, pace)
		if available(q, wood) || available(q, peak) {
			t.Fatal("half Speed ignored good-road Slow cap")
		}
		for _, target := range q.Targets {
			if target.ID == wood && !strings.Contains(target.UnavailableReason, "half Speed") {
				t.Fatalf("%+v", target)
			}
		}
	}
	slow := preview(f.actor, srd521.PaceSlow)
	tui, err := e.PreviewTravel(engine.WithActor(ctx, f.actor), f.campaign, srd521.PaceSlow)
	f.must(err)
	if tui.ExpectedRevision != slow.ExpectedRevision || !tui.Available {
		t.Fatalf("TUI diverged %+v", tui)
	}
	if !available(slow, wood) || !available(slow, peak) {
		t.Fatalf("Slow unavailable: %+v", slow)
	}
	setExhaustion(traveller, 2)
	above := preview(f.actor, srd521.PaceFast)
	if !available(above, wood) || available(above, peak) {
		t.Fatalf("Above half should retain forest road Fast and mountain road Normal: %+v", above)
	}
	stale := f.request(slow, wood)
	if _, err := e.ConfirmAction(ctx, f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("changed member revision: %v", err)
	}
	setExhaustion(absent, 4)
	if !available(preview(f.actor, srd521.PaceFast), wood) {
		t.Fatal("absentee affected party pace")
	}
	before := campaignSnapshot(t, f.campaign)
	var visitedBefore bool
	f.must(testPool.QueryRow(ctx, `SELECT player_visited FROM locations WHERE id=$1`, wood).Scan(&visitedBefore))
	saved, _ := game.ReadTravelParty(ctx, testPool, f.campaign, false)
	assertArrivalVisits := func(committed bool) {
		t.Helper()
		for _, id := range []uuid.UUID{f.actor, traveller, absent} {
			for _, dest := range []uuid.UUID{gate, wood, peak} {
				got, err := game.ReadConfirmedTravelVisit(ctx, testPool, f.campaign, id, testUserID, dest)
				want := committed && id != absent && dest == wood
				if err != nil || got != want {
					t.Fatalf("party visit for %s to %s: %v, %v; want %v", id, dest, got, err, want)
				}
			}
		}
	}
	assertArrivalVisits(false)
	req := f.request(preview(f.actor, srd521.PaceFast), wood)
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("preview wrote state")
	}
	assertArrivalVisits(false)
	// Fail each durable write stage after earlier writes in the tx.
	for _, stage := range [][2]string{{"player_characters", fmt.Sprintf("id<>'%s'::uuid OR current_location_id<>'%s'::uuid", traveller, wood)}, {"srd521_travel_parties", fmt.Sprintf("location_id<>'%s'::uuid", wood)}, {"campaign_time", "minute=0"}, {"session_logs", "player_input NOT LIKE 'Confirm Travel%'"}} {
		f.exec(fmt.Sprintf("ALTER TABLE %s ADD CONSTRAINT t01_fault CHECK (%s) NOT VALID", stage[0], stage[1]))
		_, err := f.featureEngine().ConfirmAction(ctx, f.campaign, req)
		f.exec(fmt.Sprintf("ALTER TABLE %s DROP CONSTRAINT t01_fault", stage[0]))
		if err == nil {
			t.Fatalf("no injected fault at %s", stage[0])
		}
		roster, err := game.ReadTravelParty(ctx, testPool, f.campaign, false)
		f.must(err)
		var visited bool
		f.must(testPool.QueryRow(ctx, `SELECT player_visited FROM locations WHERE id=$1`, wood).Scan(&visited))
		if visited != visitedBefore || !reflect.DeepEqual(saved, roster) || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("partial write at %s", stage[0])
		}
		assertArrivalVisits(false)
	}
	second := f.request(preview(traveller, srd521.PaceFast), wood)
	var results [2]*engine.TurnResult
	var errs [2]error
	var wg sync.WaitGroup
	for i, r := range []engine.PreparedAction{req, second} {
		wg.Add(1)
		go func(i int, r engine.PreparedAction) {
			defer wg.Done()
			results[i], errs[i] = f.featureEngine().ConfirmAction(ctx, f.campaign, r)
		}(i, r)
	}
	wg.Wait()
	win := 0
	if errs[0] != nil {
		win = 1
	}
	if errs[win] != nil || (!errors.Is(errs[1-win], engine.ErrActionRefresh) && !errors.Is(errs[1-win], engine.ErrTurnInProgress)) {
		t.Fatalf("race: %+v", errs)
	}
	assertArrivalVisits(true)
	requests := []engine.PreparedAction{req, second}
	if _, err := f.featureEngine().ConfirmAction(ctx, f.campaign, requests[1-win]); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("loser retry %v", err)
	}
	wins := requests[win]
	replay, err := f.featureEngine().ConfirmAction(ctx, f.campaign, wins)
	f.must(err)
	if !jsonEqual(t, results[win], replay) {
		t.Fatal("replay changed receipt")
	}
	assertArrivalVisits(true)
	conflict := wins
	conflict.TargetID = peak
	if _, err := f.featureEngine().ConfirmAction(ctx, f.campaign, conflict); !errors.Is(err, engine.ErrActionIDConflict) {
		t.Fatalf("changed action ID payload %v", err)
	}
	now, err := game.ReadSpellClock(ctx, testPool, f.campaign)
	f.must(err)
	if now != 28800+900 {
		t.Fatalf("clock %d", now)
	}
	for _, id := range []uuid.UUID{f.actor, traveller, absent} {
		var loc uuid.UUID
		var raw []byte
		f.must(testPool.QueryRow(ctx, `SELECT current_location_id,stats FROM player_characters WHERE id=$1`, id).Scan(&loc, &raw))
		day, err := game.ReadTravelDay(raw)
		f.must(err)
		if id == absent {
			if loc != gate || day != nil {
				t.Fatal("absentee moved or charged")
			}
		} else if loc != wood || day.TravelledOn(now) != 900 {
			t.Fatal("enrolled traveller did not move and pay exactly once")
		}
	}
	roster, err := game.ReadTravelParty(ctx, testPool, f.campaign, false)
	f.must(err)
	if roster.Location != wood || roster.Revision == p.Revision {
		t.Fatal("party position/revision not moved")
	}
	if f.faces.calls != 0 {
		t.Fatal("plain route rolled dice")
	}
}
