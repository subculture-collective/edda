//go:build integration

package handlers_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestIntegrationDimensionDoorMappedCompanion(t *testing.T) {
	f := newSorcererTable(t, 9)
	f.entitleCasting([]string{srd521.DimensionDoorSpell}, nil)
	ctx := t.Context()
	en := f.featureEngine()
	origin := f.location()
	loc := func(name string, known bool) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known) VALUES($1,$2,$3) RETURNING id`, f.campaign, name, known).Scan(&id))
		return id
	}
	spot := loc("Ruled Map Point", true)
	adjacent := loc("Ruled Companion Point", true)
	hidden := loc("Private unruled spot", false)
	makePC := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,current_location_id,abilities) SELECT campaign_id,user_id,$2,stats,hp,max_hp,level,experience,'active',current_location_id,abilities FROM player_characters WHERE id=$1 RETURNING id`, f.actor, name).Scan(&id))
		return id
	}
	companion := makePC("Willing Actor")
	bystander := makePC("Unselected Actor")
	where := func(id uuid.UUID) uuid.UUID {
		var here uuid.UUID
		f.must(testPool.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1`, id).Scan(&here))
		return here
	}
	yes := true
	down := srd521.DoorVector{0, 0, -200}
	near := srd521.DoorVector{3, 4, 0}
	adj := srd521.DoorVector{5, 0, 0}
	cast := castIntent(srd521.DimensionDoorSpell, 4)
	f.refused(cast, "mapped destination")
	pose := func() string {
		_, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, f.actor, testUserID, false)
		f.must(err)
		return game.DoorPose(pc)
	}
	r := srd521.DimensionDoorRuling{Actor: f.actor, Origin: origin, Arrival: spot, Revision: pose(), Mode: "mapped", Offset: &down, Free: &yes,
		Companion: &srd521.DimensionDoorCompanion{Actor: companion, Arrival: adjacent, FromCaster: &near, FromArrival: &adj, Free: &yes}}
	set := func(d srd521.DimensionDoorRuling) (uuid.UUID, error) {
		return en.DeclareDimensionDoor(ctx, f.campaign, testUserID, d)
	}
	routerFor := func(id uuid.UUID) http.Handler {
		db, logger := statedb.New(testPool), log.New(io.Discard)
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(id).Authenticate)
		router.Route("/campaigns/{id}", func(cr chi.Router) {
			c := (&handlers.CampaignHandlers{Queries: db, Logger: logger}).CampaignRoutes(cr)
			h := &handlers.ActionHandlers{Queries: db, Logger: logger, Engine: en}
			c.Get("/rulings/scene", h.RulingScene)
			c.Post("/rulings/dimension-door", handlers.AnyRulesWrite, h.DeclareDimensionDoor)
			c.Post("/rulings/dimension-door-consent", handlers.AnyRulesWrite, h.ConsentDimensionDoor)
		})
		return router
	}
	call := func(rt http.Handler, method, path string, body any) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		raw, _ := json.Marshal(body)
		rt.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(string(raw))))
		return rec
	}
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	if rec := call(foreign, "POST", "/rulings/dimension-door", r); rec.Code < 400 {
		t.Fatalf("foreign author %d", rec.Code)
	}
	if rec := call(owner, "POST", "/rulings/dimension-door", map[string]any{"actor_id": f.actor, "companion": []uuid.UUID{companion, bystander}}); rec.Code != 422 {
		t.Fatalf("two companions %d", rec.Code)
	}
	bad := r
	far := srd521.DoorVector{0, 0, -501}
	bad.Offset = &far
	if _, err := set(bad); err == nil {
		t.Fatal("501 feet qualified")
	}
	bad = r
	bad.Offset = nil
	if _, err := set(bad); err == nil {
		t.Fatal("inferred direction qualified")
	}
	bad = r
	bad.Arrival = hidden
	if _, err := set(bad); err == nil {
		t.Fatal("unknown portal point qualified")
	}
	twoSix := srd521.DoorVector{0, 0, 6}
	cp := *r.Companion
	cp.FromCaster = &twoSix
	bad = r
	bad.Companion = &cp
	if _, err := set(bad); err == nil {
		t.Fatal("companion six feet away qualified")
	}
	cp = *r.Companion
	cp.FromArrival = &twoSix
	bad.Companion = &cp
	if _, err := set(bad); err == nil {
		t.Fatal("arrival six feet away qualified")
	}
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, bystander, spot)
	if _, err := set(r); err == nil {
		t.Fatal("occupied spot qualified")
	}
	f.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, bystander, origin)
	if rec := call(owner, "POST", "/rulings/dimension-door", r); rec.Code != 204 {
		t.Fatalf("author %d %s", rec.Code, rec.Body)
	}
	f.refused(cast, "separately accept")
	_, caster, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	o, ok := game.ReadDoorOffer(caster)
	if !ok {
		t.Fatal("no persisted offer")
	}
	invitation := func(actor uuid.UUID) *httptest.ResponseRecorder {
		return call(owner, "GET", "/rulings/scene?actor_id="+actor.String(), nil)
	}
	if rec := invitation(companion); rec.Code != 200 || !strings.Contains(rec.Body.String(), o.ID.String()) || !strings.Contains(rec.Body.String(), "Ruled Companion Point") {
		t.Fatalf("companion view %d %s", rec.Code, rec.Body)
	}
	if rec := invitation(bystander); strings.Contains(rec.Body.String(), o.ID.String()) || strings.Contains(rec.Body.String(), "Private unruled spot") {
		t.Fatal("offer leaked to bystander")
	}
	decision := func(actor, offer uuid.UUID, willing bool) map[string]any {
		return map[string]any{"actor_id": actor, "caster_id": f.actor, "offer_id": offer, "willing": willing}
	}
	path := "/rulings/dimension-door-consent"
	for _, rec := range []*httptest.ResponseRecorder{
		call(foreign, "POST", path, decision(companion, o.ID, true)),
		call(owner, "POST", path, decision(bystander, o.ID, true)),
		call(owner, "POST", path, decision(companion, uuid.New(), true)),
	} {
		if rec.Code < 400 {
			t.Fatal("wrong source consent")
		}
	}
	if rec := call(owner, "POST", path, decision(companion, o.ID, false)); rec.Code != 204 {
		t.Fatalf("decline %d %s", rec.Code, rec.Body)
	}
	f.refused(cast, "separately accept")
	allow := func() {
		if rec := call(owner, "POST", path, decision(companion, o.ID, true)); rec.Code != 204 {
			t.Fatalf("accept %d %s", rec.Code, rec.Body)
		}
	}
	allow()
	pre := f.previewIntent(cast)
	if !pre.Available {
		t.Fatalf("not available: %+v", pre)
	}
	stale := f.request(pre, f.actor)
	if rec := call(owner, "POST", path, decision(companion, o.ID, false)); rec.Code != 204 {
		t.Fatalf("withdraw %d %s", rec.Code, rec.Body)
	}
	if _, err := en.ConfirmAction(ctx, f.campaign, stale); err == nil {
		t.Fatal("stale consent used")
	}
	allow()
	tuiView, err := en.PreviewSpellCohort(engine.WithActor(ctx, f.actor), f.campaign, srd521.DimensionDoorSpell, 4)
	if err != nil || !tuiView.Available || !strings.Contains(strings.Join(tuiView.Options, " "), "-200") {
		t.Fatalf("shared TUI spell preview: %+v, %v", tuiView, err)
	}
	proof := f.request(f.previewIntent(cast), f.actor)
	f.exec(`UPDATE locations SET updated_at=clock_timestamp() WHERE id=$1`, adjacent)
	if _, err := en.ConfirmAction(ctx, f.campaign, proof); err == nil {
		t.Fatal("old arrival geometry remained usable")
	}
	r.Revision = pose()
	newOffer, err := set(r)
	f.must(err)
	o.ID = newOffer
	allow()
	snapshot := campaignSnapshot(t, f.campaign)
	pre = f.previewIntent(cast)
	if !pre.Available || snapshot != campaignSnapshot(t, f.campaign) || where(f.actor) != origin || where(companion) != origin {
		t.Fatal("preview mutated world or unavailable")
	}
	req := f.request(pre, f.actor)
	f.rollsBack(req, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	req, result := f.races(req)
	rc := receiptAs[srd521.CohortCastReceipt](t, result)
	if rc.SlotsBefore-rc.SlotsAfter != 1 || rc.SlotLevel != 4 || rc.TimeBefore != rc.TimeAfter || where(f.actor) != spot || where(companion) != adjacent || where(bystander) != origin || rc.DimensionDoor == nil || rc.DimensionDoor.Offer != o.ID || rc.DimensionDoor.Offset != down || rc.DimensionDoor.Arrival != spot || rc.DimensionDoor.CompanionArrival == nil || *rc.DimensionDoor.CompanionArrival != adjacent {
		t.Fatalf("not one exact relocation: %+v", rc)
	}
	again, err := en.ConfirmAction(ctx, f.campaign, req)
	if err != nil || !sameTurnResult(result, again) {
		t.Fatal("receipt did not replay")
	}
	var history string
	f.must(testPool.QueryRow(ctx, `SELECT llm_response||tool_calls::text FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, f.campaign).Scan(&history))
	if !strings.Contains(history, "Dimension Door confirmed") || strings.Contains(history, adjacent.String()) || strings.Contains(history, "-200") || strings.Contains(history, companion.String()) {
		t.Fatalf("public history not redacted: %s", history)
	}
}
