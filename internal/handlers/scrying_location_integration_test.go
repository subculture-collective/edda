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

func TestIntegrationScryingPreviouslySeenFixedLocation(t *testing.T) {
	f, creature, next := scryingSensorFixture(t)
	ctx := context.Background()
	en := f.featureEngine()
	seenLoc := creature.TargetLocation
	f.exec(`UPDATE locations SET player_known=true,player_visited=true WHERE id IN ($1,$2)`, seenLoc, next)
	var heardOnly uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,player_known,player_visited) VALUES($1,'Heard only',true,false) RETURNING id`, f.campaign).Scan(&heardOnly))
	// A real prior creature save/cooldown must remain unchanged by the location
	// variant. The remaining Pact Magic slot belongs to the paid location cast.
	creature.Knowledge = "secondhand"
	f.must(en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, creature))
	first := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.ScryingSpell, 5), f.actor), 20))
	if first.After != nil || first.Scrying == nil || first.Scrying.SensorActive {
		t.Fatalf("previous creature save %+v", first)
	}
	attempts := func() int {
		return f.number(`SELECT COALESCE(jsonb_array_length(stats->'srd521_scrying_attempts'),0) FROM player_characters WHERE id=$1`, f.actor)
	}
	if attempts() != 1 {
		t.Fatal("missing actual creature history")
	}
	location := "scrying:location"
	f.refused(castIntent(location, 5), "ask the storyteller")
	yes, no := true, false
	r := srd521.ScryingLocationRuling{Profile: "scrying-seen-location-v1", CasterLocation: f.location(), Location: seenLoc, Seen: &yes, SamePlane: &yes}
	bad := r
	bad.Location = heardOnly
	bad.Seen = &no
	if en.SetScryingLocation(ctx, f.campaign, testUserID, f.actor, bad) == nil {
		t.Fatal("heard-only accepted")
	}
	bad = r
	bad.Location = uuid.New()
	if en.SetScryingLocation(ctx, f.campaign, testUserID, f.actor, bad) == nil {
		t.Fatal("unknown coordinates accepted")
	}
	bad = r
	bad.SamePlane = &no
	if en.SetScryingLocation(ctx, f.campaign, testUserID, f.actor, bad) == nil {
		t.Fatal("unknown/cross-plane source accepted")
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
			routes.Put("/character/scrying-location", handlers.AnyRulesWrite, action.SetScryingLocation)
			routes.Get("/character", character.GetCharacter)
			routes.Get("/action", action.GetActionReceipt)
		})
		return router
	}
	call := func(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return rec
	}
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	body := string(encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": r}))
	if rec := call(foreign, "PUT", "/character/scrying-location", body); rec.Code < 400 {
		t.Fatal("foreign location authorization")
	}
	if rec := call(owner, "PUT", "/character/scrying-location", body); rec.Code != 204 {
		t.Fatalf("location route %d %s", rec.Code, rec.Body)
	}
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','999') WHERE player_character_id=$1 AND properties->>'srd521_id'='crystal-ball'`, f.actor)
	f.refused(castIntent(location, 5), "1,000 GP or more")
	f.exec(`UPDATE items SET properties=jsonb_set(properties,'{value_gp}','1000') WHERE player_character_id=$1 AND properties->>'srd521_id'='crystal-ball'`, f.actor)
	f.refused(castIntent(location, 4), "level")
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(location, 5)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "no creature save") || strings.Contains(string(encodeJSON(t, p)), seenLoc.String()) || strings.Contains(string(encodeJSON(t, p)), "PRIVATE FIRST SCENE") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("private preview %+v", p)
	}
	terminal, err := en.PreviewSpellCohort(engine.WithActor(ctx, f.actor), f.campaign, location, 5)
	if err != nil || !terminal.Available || !slices.Equal(terminal.Options, p.Options) {
		t.Fatalf("terminal %+v %v", terminal, err)
	}
	req := f.request(p, f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.Scrying == nil || !receipt.Scrying.SensorActive || receipt.Scrying.SensorPending || receipt.After == nil || receipt.TimeAfter-receipt.TimeBefore != 600 || receipt.After.ExpiresAt-receipt.TimeAfter != 600 || receipt.SlotsBefore != receipt.SlotsAfter+1 || attempts() != 1 || f.faces.calls != 0 {
		t.Fatalf("fixed cast %+v", receipt)
	}
	if f.number(`SELECT quantity FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'='crystal-ball'`, f.actor) != 1 {
		t.Fatal("focus consumed")
	}
	live := func() *game.LiveScryingSensor {
		now, err := game.ReadSpellClock(ctx, testPool, f.campaign)
		f.must(err)
		sensor, err := game.ReadLiveScryingSensor(ctx, testPool, f.campaign, f.actor, now, false)
		f.must(err)
		return sensor
	}
	if s := live(); s == nil || s.Fixed == nil || s.Fixed.Location != seenLoc || s.CastID() != req.ActionID || s.Sensor.Target != uuid.Nil {
		t.Fatalf("fixed sensor %+v", s)
	}
	const seen = "A curtain moves in the previously seen chamber."
	const heard = "Wind rustles through its window."
	view := srd521.ScryingViewRuling{Cast: req.ActionID, CasterLocation: f.location(), TargetLocation: seenLoc, SamePlane: &yes, Seeing: seen, Hearing: heard}
	f.must(en.SetScryingView(ctx, f.campaign, testUserID, f.actor, view))
	observe := func() {
		p := f.cast("scrying:observe", 0)
		if !p.Available || len(p.Costs) != 0 {
			t.Fatalf("observation %+v", p)
		}
		r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor)))
		if len(r.Results) != 2 || r.Results[0].Outcome != seen || r.Results[1].Outcome != heard || r.After == nil || r.After.ID != req.ActionID.String() {
			t.Fatalf("view %+v", r)
		}
	}
	observe()
	// A real creature present in the location departs using the actual NPC
	// movement owner. The stationary location spell does not follow it.
	move := tools.NewUpdateNPCHandler(game.NewNPCService(statedb.New(testPool)))
	_, err = move.Handle(tools.WithCurrentCampaignID(ctx, f.campaign), map[string]any{"npc_id": f.target.String(), "location_id": next.String()})
	f.must(err)
	if s := live(); s == nil || s.Fixed == nil || s.TargetLocation != seenLoc || s.CastID() != req.ActionID {
		t.Fatalf("sensor moved %+v", s)
	}
	observe()
	r.Location = next
	f.must(en.SetScryingLocation(ctx, f.campaign, testUserID, f.actor, r))
	if s := live(); s == nil || s.TargetLocation != seenLoc {
		t.Fatal("new placement moved live sensor")
	}
	wrong := view
	wrong.TargetLocation = next
	if en.SetScryingView(ctx, f.campaign, testUserID, f.actor, wrong) == nil {
		t.Fatal("moving location view accepted")
	}
	if rec := call(owner, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code != 200 || strings.Contains(rec.Body.String(), seenLoc.String()) || strings.Contains(rec.Body.String(), "PRIVATE FIRST SCENE") {
		t.Fatalf("cast privacy %d %s", rec.Code, rec.Body)
	}
	if rec := call(owner, "GET", "/character", ""); rec.Code != 200 || strings.Contains(rec.Body.String(), "srd521_scrying_location_sensor") || strings.Contains(rec.Body.String(), seen) {
		t.Fatalf("sheet privacy %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", "/character", ""); rec.Code < 400 {
		t.Fatal("foreign sheet")
	}
	// A real visual spell sees the same stationary orb, not the creature's
	// new scene and never the caster's physical location.
	source := newCoverage5Table(t, srd521.SeeInvisibilitySpell)
	clone := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,abilities,current_location_id) SELECT $1,user_id,$2,stats,hp,max_hp,level,experience,status,abilities,$3 FROM player_characters WHERE id=$4 RETURNING id`, f.campaign, name, seenLoc, source.actor).Scan(&id))
		return id
	}
	ordinary, observer := clone("Ordinary fixed witness"), clone("Fixed sensor seer")
	o := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: f.campaign, actor: observer, target: f.target}, faces: &fallFaces{}}
	clear := true
	feet := 5
	orb := srd521.ClairvoyanceOrbRuling{Caster: f.actor, Cast: req.ActionID, Location: seenLoc, Distance: &feet, ClearPath: &clear, Light: "bright", Obscurement: "none"}
	visible := func(id uuid.UUID) bool {
		row, err := statedb.New(testPool).GetPlayerCharacterByID(ctx, dbutil.ToPgtype(id))
		f.must(err)
		sh, err := game.ProjectCharacterSheet(ctx, testPool, row)
		f.must(err)
		return slices.ContainsFunc(sh.Capabilities, func(c srd521.Capability) bool { return c.ID == "scrying-visible-orb" })
	}
	f.must(en.SetScryingOrb(ctx, f.campaign, testUserID, ordinary, orb))
	o.roll(o.request(o.cast(srd521.SeeInvisibilitySpell, 2), observer))
	f.must(en.SetScryingOrb(ctx, f.campaign, testUserID, observer, orb))
	if visible(ordinary) || !visible(observer) {
		t.Fatal("stationary orb lacked real observer authority")
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration}), uuid.Nil))
	if live() != nil || f.cast("scrying:observe", 0).Available || visible(observer) {
		t.Fatal("fixed sensor survived end")
	}
}
