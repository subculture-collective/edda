//go:build integration

package handlers_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationPrivateSanctumBoundedCube(t *testing.T) {
	f := newWizardCastTable(t, srd521.PrivateSanctumSpell)
	en := f.featureEngine()
	route := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			cr := c.CampaignRoutes(r)
			cr.Put("/character/private-sanctum", handlers.AnyRulesWrite, a.SetPrivateSanctumPlacement)
			cr.Get("/action", a.GetActionReceipt)
		})
		return r
	}
	client, foreign := route(testUserID), route(uuid.New())
	call := func(router http.Handler, p game.SanctumPlacementInput) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/campaigns/"+f.campaign.String()+"/character/private-sanctum", strings.NewReader(string(encodeJSON(t, map[string]any{"actor_id": f.actor, "placement": p})))))
		return w
	}
	stage := func(p game.SanctumPlacementInput) {
		if rr := call(client, p); rr.Code != 204 {
			t.Fatalf("stage %d %s", rr.Code, rr.Body)
		}
	}
	yes, no := true, false
	dist := 120
	point := uuid.New()
	placement := game.SanctumPlacementInput{SanctumCube: srd521.SanctumCube{Location: f.location(), Point: point, Corner: []int{37251, -28, 91447}, Side: 100}, Distance: &dist, Known: &yes, ClearPath: &yes}
	if rr := call(foreign, placement); rr.Code < 400 {
		t.Fatal("foreign authored cube")
	}
	noScene := placement
	noScene.Location = uuid.New()
	rng := 121
	outside := placement
	outside.Distance = &rng
	oversized, undersized := placement, placement
	oversized.Side, undersized.Side = 101, 4
	p2 := placement
	p2.Corner = []int{1, 2}
	hidden := placement
	hidden.Known = &no
	blocked := placement
	blocked.ClearPath = &no
	for _, p := range []game.SanctumPlacementInput{noScene, outside, oversized, undersized, p2, hidden, blocked} {
		before := campaignSnapshot(t, f.campaign)
		if rr := call(client, p); rr.Code < 400 || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("bad ruling accepted %d %s: %+v", rr.Code, rr.Body, p)
		}
	}
	spell := srd521.PrivateSanctumSpell
	f.refused(castIntent(spell, 4), "No known Private Sanctum cube")
	stage(placement)
	f.refused(castIntent(spell, 5), "level 4 slot")
	for _, c := range []struct{ field, reason string }{{"verbal", "verbal"}, {"somatic", "somatic"}, {"focus", "Material"}} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2::text],'false') WHERE id=$1`, f.actor, c.field)
		f.refused(castIntent(spell, 4), c.reason)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','casting',$2::text],'true') WHERE id=$1`, f.actor, c.field)
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(spell, 4)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != point || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "campaign-minute", Amount: 10}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-4", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, point)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	ward := r.PrivateSanctum
	if ward == nil || ward.Cast != req.ActionID || ward.Caster != f.actor || ward.Cube.Point != point ||
		!slices.Equal(ward.Cube.Opposite(), []int{37351, 72, 91547}) || r.TimeAfter-r.TimeBefore != 600 || r.After != nil ||
		r.SlotsBefore-r.SlotsAfter != 1 || ward.ExpiresAt-ward.StartedAt != 86400 {
		t.Fatalf("receipt %+v, ward %+v", r, ward)
	}
	stage(placement)
	mismatch := placement
	mismatch.Corner = []int{3, 4, 5}
	stage(mismatch)
	f.refused(castIntent(spell, 4), "No known Private Sanctum cube")
	stage(placement)
	status := spell + ":" + srd521.PrivateSanctumStatus
	f.refused(castIntent(status, 4), "spends no slot")
	read := func() srd521.CohortCastReceipt {
		p := f.cast(status, 0)
		if !p.Available || len(p.Costs) != 0 {
			t.Fatalf("status %+v", p)
		}
		r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, point)))
		if r.SlotsAfter != r.SlotsBefore || r.TimeAfter != r.TimeBefore {
			t.Fatalf("status costs %+v", r)
		}
		return r
	}
	if got := read(); !strings.Contains(got.Reason, "is active") || got.PrivateSanctum.Cast != ward.Cast {
		t.Fatalf("status %+v", got)
	}
	small := placement
	small.Point, small.Side, small.Corner = uuid.New(), 5, []int{0, 0, 0}
	stage(small)
	tiny := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(spell, 4), small.Point)))
	if tiny.PrivateSanctum == nil || tiny.PrivateSanctum.Cube.Side != 5 {
		t.Fatalf("minimum cube %+v", tiny)
	}
	setClock := func(second int) {
		f.exec(`UPDATE campaign_time SET day=1+($2::int/86400),hour=($2::int%86400)/3600,minute=($2::int%3600)/60,second=$2::int%60 WHERE campaign_id=$1`, f.campaign, second)
	}
	setClock(ward.ExpiresAt - 1)
	stage(placement)
	if got := read(); !got.PrivateSanctum.Live(got.TimeAfter) {
		t.Fatalf("expired early %+v", got)
	}
	setClock(ward.ExpiresAt)
	statusResult := read()
	if statusResult.PrivateSanctum.Live(statusResult.TimeAfter) || !strings.Contains(statusResult.Reason, "has expired") {
		t.Fatalf("expiry %+v", statusResult)
	}
	if strings.Contains(f.characterBody(), "37251") || strings.Contains(f.characterBody(), point.String()) {
		t.Fatal("private coordinates leaked in character")
	}
	if leaked := f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response||tool_calls::text) LIKE '%37251%'`, f.campaign); leaked != 0 {
		t.Fatal("private coordinates in public history")
	}
	for _, h := range []http.Handler{client, foreign} {
		got := httptest.NewRecorder()
		h.ServeHTTP(got, httptest.NewRequest(http.MethodGet, "/campaigns/"+f.campaign.String()+"/action?action_id="+req.ActionID.String(), nil))
		if (h == client) != strings.Contains(got.Body.String(), "37251") {
			t.Fatalf("receipt privacy %d %s", got.Code, got.Body)
		}
	}
}
