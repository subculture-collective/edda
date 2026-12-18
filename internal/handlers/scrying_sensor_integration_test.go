//go:build integration

package handlers_test

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func scryingSensorFixture(t *testing.T) (*featureTable, srd521.ScryingRuling, uuid.UUID) {
	f := newWarlockTable(t, 9, map[string]any{}, srd521.ScryingSpell)
	ctx := context.Background()
	f.openFoe()
	f.spellRuled(f.target)
	var a, b uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'PRIVATE FIRST SCENE','room') RETURNING id`, f.campaign).Scan(&a))
	f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'PRIVATE SECOND SCENE','room') RETURNING id`, f.campaign).Scan(&b))
	f.exec(`UPDATE npcs SET location_id=$2 WHERE id=$1`, f.target, a)
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Crystal ball','misc','common',1,'{"srd521_id":"crystal-ball","value_gp":1000}')`, f.campaign, f.actor)
	yes := true
	distance := 10
	return f, srd521.ScryingRuling{Profile: "scrying-subject-v1", CasterLocation: f.location(), Target: f.target, TargetLocation: a, SamePlane: &yes, Knowledge: "extensive", Connection: "none", SensorDistance: &distance}, b
}
func TestIntegrationScryingMobileSensor(t *testing.T) {
	f, r, next := scryingSensorFixture(t)
	ctx := context.Background()
	en := f.featureEngine()
	bad := r
	tooFar := 11
	bad.SensorDistance = &tooFar
	if err := en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, bad); err == nil {
		t.Fatal("11ft sensor accepted")
	}
	f.must(en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, r))
	p := f.cast(srd521.ScryingSpell, 5)
	if !p.Available {
		t.Fatalf("cast %+v", p)
	}
	before := campaignSnapshot(t, f.campaign)
	npcs := f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1`, f.campaign)
	items := f.number(`SELECT count(*) FROM items WHERE campaign_id=$1`, f.campaign)
	req := f.request(p, f.actor)
	f.rollsBack(req, []int{3}, actionStages...)
	req, raw := f.races(req, 3)
	f.replays(req, raw)
	result := receiptAs[srd521.CohortCastReceipt](t, raw)
	if result.Scrying == nil || !result.Scrying.SensorActive || result.Scrying.SensorPending || result.After == nil || result.TimeAfter-result.TimeBefore != 600 || campaignSnapshot(t, f.campaign) == before {
		t.Fatalf("cast %+v", result)
	}
	if f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1`, f.campaign) != npcs || f.number(`SELECT count(*) FROM items WHERE campaign_id=$1`, f.campaign) != items {
		t.Fatal("sensor became attackable entity")
	}
	live := func() *game.LiveScryingSensor {
		t.Helper()
		now, err := game.ReadSpellClock(ctx, testPool, f.campaign)
		f.must(err)
		s, err := game.ReadLiveScryingSensor(ctx, testPool, f.campaign, f.actor, now, false)
		f.must(err)
		return s
	}
	s := live()
	if s == nil || s.Sensor.RelativeDistance != 10 || s.TargetLocation != r.TargetLocation || !s.PlaneKnown || s.Sensor.Cast != req.ActionID {
		t.Fatalf("sensor %+v", s)
	}
	observe := "scrying:observe"
	f.refused(castIntent(observe, 0), "No current authorized")
	yes := true
	no := false
	const seen1 = "A blue flag moves behind the known subject."
	const heard1 = "The subject whistles one long note."
	const seen2 = "A green lamp swings near the subject."
	const heard2 = "Rain falls loudly around the subject."
	view := srd521.ScryingViewRuling{Cast: req.ActionID, CasterLocation: f.location(), TargetLocation: r.TargetLocation, SamePlane: &yes, Seeing: seen1, Hearing: heard1}
	if en.SetScryingView(ctx, f.campaign, uuid.New(), f.actor, view) == nil {
		t.Fatal("foreign view author")
	}
	routerFor := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		campaign := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
		character := &handlers.CharacterHandlers{Queries: q, Logger: logger, Pool: testPool}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := campaign.CampaignRoutes(r)
			routes.Put("/character/scrying-view", handlers.AnyRulesWrite, action.SetScryingView)
			routes.Put("/character/scrying-orb", handlers.AnyRulesWrite, action.SetScryingOrb)
			routes.Get("/character", character.GetCharacter)
		})
		return router
	}
	call := func(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return rec
	}
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	body := string(encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": view}))
	if rec := call(foreign, "PUT", "/character/scrying-view", body); rec.Code < 400 {
		t.Fatal("foreign view accepted")
	}
	if rec := call(owner, "PUT", "/character/scrying-view", body); rec.Code != 204 {
		t.Fatalf("owner view %d %s", rec.Code, rec.Body)
	}
	read := func(seen, heard string) {
		t.Helper()
		p := f.cast(observe, 0)
		if !p.Available || len(p.Costs) != 0 || strings.Contains(string(encodeJSON(t, p)), seen) || strings.Contains(string(encodeJSON(t, p)), heard) {
			t.Fatalf("private preview %+v", p)
		}
		terminal, err := en.PreviewSpellCohort(engine.WithActor(ctx, f.actor), f.campaign, observe, 0)
		if err != nil || !terminal.Available || !slices.Equal(terminal.Options, p.Options) {
			t.Fatalf("terminal %+v %v", terminal, err)
		}
		req := f.request(p, f.actor)
		f.rollsBack(req, nil, actionStages...)
		req, result := f.races(req)
		f.replays(req, result)
		receipt := receiptAs[srd521.CohortCastReceipt](t, result)
		if receipt.SlotLevel != 0 || receipt.SlotsAfter != receipt.SlotsBefore || receipt.After == nil || len(receipt.Results) != 2 || receipt.Results[0].Outcome != seen || receipt.Results[1].Outcome != heard {
			t.Fatalf("view receipt %+v", receipt)
		}
	}
	read(seen1, heard1)
	// Observer has an actual source-specific See Invisibility cast. A separate
	// ordinary receiver at the same place does not automatically detect the orb.
	source := newCoverage5Table(t, srd521.SeeInvisibilitySpell)
	clone := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,abilities,current_location_id) SELECT $1,user_id,$2,stats,hp,max_hp,level,experience,status,abilities,$3 FROM player_characters WHERE id=$4 RETURNING id`, f.campaign, name, r.TargetLocation, source.actor).Scan(&id))
		return id
	}
	ordinary, observer := clone("Ordinary"), clone("Seer")
	o := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: f.campaign, actor: observer, target: f.target}, faces: &fallFaces{}}
	clear := true
	feet := 5
	orb := srd521.ClairvoyanceOrbRuling{Caster: f.actor, Cast: req.ActionID, Location: r.TargetLocation, Distance: &feet, ClearPath: &clear, Light: "bright", Obscurement: "none"}
	visible := func(id uuid.UUID) bool {
		row, err := statedb.New(testPool).GetPlayerCharacterByID(ctx, dbutil.ToPgtype(id))
		f.must(err)
		sh, err := game.ProjectCharacterSheet(ctx, testPool, row)
		f.must(err)
		return slices.ContainsFunc(sh.Capabilities, func(c srd521.Capability) bool {
			return c.ID == "scrying-visible-orb" && strings.Contains(c.Label, "luminous orb")
		})
	}
	if visible(observer) || visible(ordinary) {
		t.Fatal("automatic detection")
	}
	f.must(en.SetScryingOrb(ctx, f.campaign, testUserID, ordinary, orb))
	f.must(en.SetScryingOrb(ctx, f.campaign, testUserID, observer, orb))
	if visible(observer) || visible(ordinary) {
		t.Fatal("unqualified sight")
	}
	o.roll(o.request(o.cast(srd521.SeeInvisibilitySpell, 2), observer))
	f.must(en.SetScryingOrb(ctx, f.campaign, testUserID, observer, orb))
	if !visible(observer) || visible(ordinary) {
		t.Fatal("actual sight not receiver-specific")
	}
	orbBody := string(encodeJSON(t, map[string]any{"actor_id": observer, "ruling": orb}))
	if rec := call(foreign, "PUT", "/character/scrying-orb", orbBody); rec.Code < 400 {
		t.Fatal("foreign orb accepted")
	}
	if rec := call(owner, "PUT", "/character/scrying-orb", orbBody); rec.Code != 204 {
		t.Fatalf("owner orb %d %s", rec.Code, rec.Body)
	}
	if rec := call(owner, "GET", "/character", ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "luminous orb") || strings.Contains(rec.Body.String(), seen1) || strings.Contains(rec.Body.String(), heard1) || strings.Contains(rec.Body.String(), f.actor.String()) {
		t.Fatalf("observer projection %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", "/character", ""); rec.Code < 400 || strings.Contains(rec.Body.String(), "luminous orb") {
		t.Fatal("foreign observer projection")
	}
	move := tools.NewUpdateNPCHandler(game.NewNPCService(statedb.New(testPool)))
	// A real change to the target row in the same scene invalidates both old
	// observer geometry and authored sensory facts, without moving the sensor.
	_, err := move.Handle(tools.WithCurrentCampaignID(ctx, f.campaign), map[string]any{"npc_id": f.target.String(), "description": "Changed actual description."})
	f.must(err)
	if f.cast(observe, 0).Available || visible(observer) {
		t.Fatal("stale same-scene facts or observer geometry")
	}
	f.must(en.SetScryingView(ctx, f.campaign, testUserID, f.actor, view))
	f.must(en.SetScryingOrb(ctx, f.campaign, testUserID, observer, orb))

	// The established NPC relocation owner moves the target. Sensor follows
	// the actual target ID; no cached scene or invented travel path.
	pending := f.request(f.cast(observe, 0), f.actor)
	_, err = move.Handle(tools.WithCurrentCampaignID(ctx, f.campaign), map[string]any{"npc_id": f.target.String(), "location_id": next.String()})
	f.must(err)
	if _, err := en.ConfirmAction(ctx, f.campaign, pending); err == nil {
		t.Fatal("old destination view accepted")
	}
	if s := live(); s == nil || s.TargetLocation != next || s.Sensor.RelativeDistance != 10 || s.Sensor.Cast != req.ActionID || s.PlaneKnown {
		t.Fatalf("moving sensor %+v", s)
	}
	if visible(observer) {
		t.Fatal("orb stayed in previous scene")
	}
	if en.SetScryingView(ctx, f.campaign, testUserID, f.actor, view) == nil {
		t.Fatal("stale scene authorization accepted")
	}
	view.TargetLocation = next
	view.Seeing = seen2
	view.Hearing = heard2
	view.SamePlane = &no
	if en.SetScryingView(ctx, f.campaign, testUserID, f.actor, view) == nil {
		t.Fatal("cross-plane observation accepted")
	}
	view.SamePlane = &yes
	f.must(en.SetScryingView(ctx, f.campaign, testUserID, f.actor, view))
	read(seen2, heard2)
	if n := f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response LIKE '%PRIVATE FIRST SCENE%' OR llm_response LIKE '%PRIVATE SECOND SCENE%' OR tool_calls::text LIKE '%'||$2||'%' OR tool_calls::text LIKE '%'||$3||'%')`, f.campaign, seen1, heard2); n != 0 {
		t.Fatal("public history disclosed remote view")
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration}), uuid.Nil))
	if live() != nil || f.cast(observe, 0).Available {
		t.Fatal("sensor survived concentration")
	}
}
func TestIntegrationScryingSuccessfulSaveNoSensor(t *testing.T) {
	f, r, _ := scryingSensorFixture(t)
	ctx := context.Background()
	r.Knowledge = "secondhand"
	f.must(f.featureEngine().SetScryingRuling(ctx, f.campaign, testUserID, f.actor, r))
	req := f.request(f.cast(srd521.ScryingSpell, 5), f.actor)
	result := receiptAs[srd521.CohortCastReceipt](t, f.roll(req, 20))
	if result.Scrying == nil || result.Scrying.SensorActive || result.Scrying.SensorPending || result.After != nil {
		t.Fatalf("successful save %+v", result)
	}
	now, err := game.ReadSpellClock(ctx, testPool, f.campaign)
	f.must(err)
	sensor, err := game.ReadLiveScryingSensor(ctx, testPool, f.campaign, f.actor, now, false)
	f.must(err)
	if sensor != nil {
		t.Fatal("successful save left a sensor")
	}
}
