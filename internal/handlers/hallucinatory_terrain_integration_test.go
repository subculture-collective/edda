//go:build integration

package handlers_test

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationHallucinatoryTerrainNaturalWitness(t *testing.T) {
	f := newWarlockTable(t, 7, map[string]any{}, srd521.HallucinatoryTerrainSpell)
	f.spellRuled(f.target)
	place := f.location()
	f.exec(`UPDATE locations SET location_type='field' WHERE id=$1`, place)
	en := f.featureEngine()
	yes, no := true, false
	near, far := 300, 301
	cube := srd521.SanctumCube{Location: place, Point: uuid.New(), Corner: []int{0, 0, 0}, Side: 150}
	p := srd521.HallucinatoryPlacement{SanctumCube: cube, Distance: &near, ClearPath: &yes, Natural: "field", Apparent: "pond"}
	intent := castIntent(srd521.HallucinatoryTerrainSpell, 4)
	f.refused(intent, "natural 150-foot cube")
	call := func(user uuid.UUID, method, path string, body any) *httptest.ResponseRecorder {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			z := c.CampaignRoutes(r)
			z.Put("/character/hallucinatory-terrain", handlers.AnyRulesWrite, a.HallucinatoryTerrainRuling)
			z.Get("/action", a.GetActionReceipt)
		})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(string(encodeJSON(t, body)))))
		return w
	}
	stage := func(user uuid.UUID, p *srd521.HallucinatoryPlacement, w *srd521.TerrainWitness) *httptest.ResponseRecorder {
		return call(user, "PUT", "/character/hallucinatory-terrain", map[string]any{"actor_id": f.actor, "placement": p, "witness": w})
	}
	apply := func(p *srd521.HallucinatoryPlacement, w *srd521.TerrainWitness) {
		t.Helper()
		if r := stage(testUserID, p, w); r.Code != 204 {
			t.Fatalf("stage refused %d %s", r.Code, r.Body)
		}
	}
	if r := stage(uuid.New(), &p, nil); r.Code < 400 {
		t.Fatal("foreign caster")
	}
	for _, edit := range []func(*srd521.HallucinatoryPlacement){
		func(x *srd521.HallucinatoryPlacement) { x.Side = 151 },
		func(x *srd521.HallucinatoryPlacement) { x.Distance = &far },
		func(x *srd521.HallucinatoryPlacement) { x.ClearPath = &no },
		func(x *srd521.HallucinatoryPlacement) { x.Natural = "hill" },
		func(x *srd521.HallucinatoryPlacement) { x.Apparent = "stone castle" },
	} {
		x := p
		edit(&x)
		if r := stage(testUserID, &x, nil); r.Code < 400 {
			t.Fatalf("invalid terrain %+v accepted", x)
		}
	}
	apply(&p, nil)
	f.refused(castIntent(srd521.HallucinatoryTerrainSpell, 3), "level 4")
	req := f.request(f.cast(srd521.HallucinatoryTerrainSpell, 4), p.Point)
	f.rollsBack(req, nil, choiceStages...)
	req, result := f.races(req)
	placed := receiptAs[srd521.CohortCastReceipt](t, result)
	if placed.HallucinatoryTerrain == nil || placed.HallucinatoryTerrain.Cast != req.ActionID ||
		placed.SlotsBefore-placed.SlotsAfter != 1 || placed.SlotLevel != 4 || placed.After != nil ||
		placed.TimeAfter-placed.TimeBefore != 600 || placed.HallucinatoryTerrain.StartedAt != placed.TimeAfter {
		t.Fatalf("placed %+v", placed)
	}
	f.replays(req, result)
	entry := srd521.HallucinatoryTerrainSpell + ":" + srd521.HallucinatoryWitness
	f.refused(castIntent(entry, 0), "No current authorized witness")
	w := srd521.TerrainWitness{Cast: req.ActionID, Point: p.Point, Creature: f.target, Scene: place, Position: []int{150, 15, 12}, Sees: &yes, Hears: &yes, Smells: &yes}
	bad := w
	bad.Position = []int{151, 15, 12}
	if r := stage(testUserID, nil, &bad); r.Code < 400 {
		t.Fatal("outside witness")
	}
	bad = w
	bad.Cast = uuid.New()
	if r := stage(testUserID, nil, &bad); r.Code < 400 {
		t.Fatal("foreign cast witness")
	}
	bad = w
	bad.Creature = uuid.New()
	apply(nil, &bad)
	f.refused(castIntent(entry, 0), "No known living creature")
	apply(nil, &w)
	reviewReq := f.request(f.cast(entry, 0), f.target)
	review := f.roll(reviewReq)
	r := receiptAs[srd521.CohortCastReceipt](t, review)
	if r.TerrainPresentation == nil || r.TerrainPresentation.Look != "an open pond" || r.TerrainPresentation.Sound != "gentle ripples" || r.TerrainPresentation.Smell != "damp pond weeds" ||
		r.SlotsBefore != r.SlotsAfter || r.TimeAfter != r.TimeBefore {
		t.Fatalf("terrain perception: %+v", r)
	}
	f.replays(reviewReq, review)
	w.Hears, w.Smells = &no, &no
	apply(nil, &w)
	narrow := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(entry, 0), f.target)))
	if narrow.TerrainPresentation == nil || narrow.TerrainPresentation.Look != "an open pond" || narrow.TerrainPresentation.Sound != "" || narrow.TerrainPresentation.Smell != "" {
		t.Fatalf("sense scoping: %+v", narrow)
	}
	var actual string
	f.must(testPool.QueryRow(t.Context(), `SELECT location_type FROM locations WHERE id=$1`, place).Scan(&actual))
	if actual != "field" {
		t.Fatalf("illusion mutated actual terrain: %q", actual)
	}
	if w := call(uuid.New(), "GET", "/action?action_id="+reviewReq.ActionID.String(), nil); w.Code < 400 || strings.Contains(w.Body.String(), "damp pond weeds") {
		t.Fatal("foreign witness receipt")
	}
	var leaked bool
	f.must(testPool.QueryRow(t.Context(), `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND row_to_json(session_logs)::text LIKE '%'||$2||'%')`, f.campaign, p.Point.String()).Scan(&leaked))
	if leaked {
		t.Fatal("public history exposed private point")
	}
	// Newer equal-strength appearance wins only where the actual cubes
	// overlap; the first still governs its own remaining footprint.
	later := p
	later.Point = uuid.New()
	later.Corner = []int{100, 0, 0}
	later.Apparent = "marsh"
	apply(&later, nil)
	secondReq := f.request(f.cast(srd521.HallucinatoryTerrainSpell, 4), later.Point)
	second := receiptAs[srd521.CohortCastReceipt](t, f.roll(secondReq))
	if second.HallucinatoryTerrain == nil || second.HallucinatoryTerrain.Cast != secondReq.ActionID {
		t.Fatal("newer terrain was not placed")
	}
	if deny := stage(testUserID, nil, &w); deny.Code < 400 {
		t.Fatal("older overlapping terrain applied")
	}
	byLater := w
	byLater.Point, byLater.Cast = later.Point, secondReq.ActionID
	apply(nil, &byLater)
	got := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(entry, 0), f.target)))
	if got.TerrainPresentation == nil || got.TerrainPresentation.Look != "a reed marsh" {
		t.Fatalf("newest natural presentation %+v", got)
	}
	w.Position = []int{50, 15, 12}
	apply(nil, &w)
	firstOnly := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(entry, 0), f.target)))
	if firstOnly.TerrainPresentation == nil || firstOnly.TerrainPresentation.Look != "an open pond" {
		t.Fatal("new cast erased the old non-overlapping area")
	}
	f.exec(`UPDATE campaign_time SET day=2,hour=8,minute=9,second=59 WHERE campaign_id=$1`, f.campaign)
	apply(nil, &w)
	f.roll(f.request(f.cast(entry, 0), f.target))
	f.exec(`UPDATE campaign_time SET day=2,hour=8,minute=10,second=0 WHERE campaign_id=$1`, f.campaign)
	if r := stage(testUserID, nil, &w); r.Code < 400 {
		t.Fatal("terrain lasted past the exact 24-hour boundary")
	}
}
