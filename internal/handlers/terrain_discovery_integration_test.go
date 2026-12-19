//go:build integration

package handlers_test

import (
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestIntegrationTerrainDiscoveryIndependentStudy(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{}, srd521.HallucinatoryTerrainSpell)
	f.exec(`UPDATE locations SET location_type='field' WHERE id=$1`, f.location())
	en := f.featureEngine()
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	observer := func(name string) uuid.UUID {
		var id uuid.UUID
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id)VALUES($1,$2,$3,$4,10,10,1,'active','[]',$5) RETURNING id`, f.campaign, testUserID, name, stats, f.location()).Scan(&id))
		return id
	}
	first, second, unruled := observer("Study observer"), observer("Touch observer"), observer("Other")
	yes := true
	n := 300
	d := srd521.HallucinatoryPlacement{SanctumCube: srd521.SanctumCube{Location: f.location(), Point: uuid.New(), Corner: []int{0, 0, 0}, Side: 150}, Distance: &n, ClearPath: &yes, Natural: "field", Apparent: "pond"}
	f.must(en.SetHallucinatoryTerrain(t.Context(), f.campaign, testUserID, f.actor, &d, nil))
	origin := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.HallucinatoryTerrainSpell, 5), d.Point)))
	if origin.HallucinatoryTerrain == nil || origin.HallucinatoryTerrain.DC != 15 {
		t.Fatalf("source DC %+v", origin.HallucinatoryTerrain)
	}
	ruling := func(actor uuid.UUID, touch bool) srd521.TerrainDiscoveryRuling {
		return srd521.TerrainDiscoveryRuling{Caster: f.actor, Witness: srd521.TerrainWitness{Cast: origin.HallucinatoryTerrain.Cast, Point: d.Point, Creature: actor, Scene: d.Location, Position: []int{5, 5, 5}, Sees: &yes, Hears: &yes, Smells: &yes}, ObviousTouch: touch}
	}
	set := func(actor uuid.UUID, r srd521.TerrainDiscoveryRuling) error {
		return en.SetTerrainDiscovery(t.Context(), f.campaign, testUserID, actor, r)
	}
	if en.SetTerrainDiscovery(t.Context(), f.campaign, uuid.New(), first, ruling(first, false)) == nil {
		t.Fatal("foreign")
	}
	bad := ruling(first, false)
	bad.Witness.Position = []int{151, 0, 0}
	if set(first, bad) == nil {
		t.Fatal("outside cube")
	}
	f.must(set(first, ruling(first, false)))
	f.must(set(second, ruling(second, true)))
	route := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		h := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			rr := c.CampaignRoutes(r)
			rr.Put("/character/terrain-discovery", handlers.AnyRulesWrite, a.TerrainDiscoveryRuling)
			rr.Get("/character/action-preview", h.PreviewAction)
			rr.Get("/action", a.GetActionReceipt)
		})
		return r
	}
	client := route(testUserID)
	preview := func(id uuid.UUID, mode string) *game.ActionPreview {
		path := "/character/action-preview?actor_id=" + id.String() + "&kind=" + mode
		if mode == srd521.TerrainStudy {
			path = "/character/action-preview?actor_id=" + id.String() + "&kind=ability-check&entry_id=" + mode
		}
		rec := httptest.NewRecorder()
		client.ServeHTTP(rec, httptest.NewRequest("GET", "/campaigns/"+f.campaign.String()+path, nil))
		if rec.Code != 200 {
			t.Fatalf("preview %d %s", rec.Code, rec.Body)
		}
		var out game.ActionPreview
		f.must(json.Unmarshal(rec.Body.Bytes(), &out))
		return &out
	}
	observe := func(id uuid.UUID) string { return strings.Join(preview(id, srd521.TerrainObserve).Options, " ") }
	if !strings.Contains(observe(first), "pond") || strings.Contains(observe(first), "field") || observe(unruled) != "" {
		t.Fatal("private sensory observation")
	}
	if preview(first, srd521.TerrainTouch).Available || preview(second, srd521.TerrainStudy).Available {
		t.Fatal("wrong tactile/Study path")
	}
	p := preview(first, srd521.TerrainStudy)
	terminal, err := en.PreviewMajorObservation(t.Context(), f.campaign, first, srd521.TerrainStudy)
	if err != nil || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("parity %+v %+v %v", p, terminal, err)
	}
	fail := receiptAs[srd521.TerrainDiscoveryReceipt](t, f.roll(f.request(p, uuid.Nil), 14-p.Modifier.Value))
	if fail.Discerned || fail.Check == nil || fail.Check.DC != nil {
		t.Fatalf("failed check %+v", fail)
	}
	p = preview(first, srd521.TerrainStudy)
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, []int{15 - p.Modifier.Value}, actionStages...)
	req, result := f.races(req, 15-p.Modifier.Value)
	f.replays(req, result)
	good := receiptAs[srd521.TerrainDiscoveryReceipt](t, result)
	if !good.Discerned || good.Check == nil || good.Check.Skill != "investigation" || good.Check.DC != nil || !strings.Contains(good.OutcomeText, "superimposed") {
		t.Fatalf("checked %+v", good)
	}
	if !strings.Contains(observe(first), "real open field") || strings.Contains(observe(second), "real open field") {
		t.Fatal("observer-specific knowledge")
	}
	req = f.request(preview(second, srd521.TerrainTouch), uuid.Nil)
	f.rollsBack(req, nil, actionStages...)
	req, result = f.races(req)
	f.replays(req, result)
	touch := receiptAs[srd521.TerrainDiscoveryReceipt](t, result)
	if !touch.Discerned || touch.Check != nil || !strings.Contains(observe(second), "real open field") {
		t.Fatalf("tactile %+v", touch)
	}
}
