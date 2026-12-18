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
	f.refused(castIntent(spell+":"+srd521.PrivateSanctumExpand, 4), "level 5 or higher paid slot")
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

func TestIntegrationPrivateSanctumPermanenceAndExpansion(t *testing.T) {
	f := newWizardCastTable(t, srd521.PrivateSanctumSpell)
	en := f.featureEngine()
	yes := true
	distance := 120
	placement := game.SanctumPlacementInput{SanctumCube: srd521.SanctumCube{Location: f.location(), Point: uuid.New(), Corner: []int{-50, -110, 13}, Side: 100}, Distance: &distance, Known: &yes, ClearPath: &yes}
	spell := srd521.PrivateSanctumSpell
	expand := spell + ":" + srd521.PrivateSanctumExpand
	stage := func() {
		t.Helper()
		f.must(en.SetPrivateSanctumPlacement(t.Context(), f.campaign, testUserID, f.actor, placement))
	}
	finish := func(entry string, slot int, check bool) *srd521.SanctumWard {
		t.Helper()
		stage()
		p := f.cast(entry, slot)
		if !p.Available {
			t.Fatalf("cast %s %d %+v", entry, slot, p)
		}
		req := f.request(p, placement.Point)
		var r srd521.CohortCastReceipt
		if check {
			f.rollsBack(req, nil, actionStages...)
			saved, result := f.races(req)
			f.replays(saved, result)
			r = receiptAs[srd521.CohortCastReceipt](t, result)
		} else {
			r = receiptAs[srd521.CohortCastReceipt](t, f.roll(req))
		}
		if r.PrivateSanctum == nil || r.SlotLevel != slot || r.PrivateSanctum.PaidSlot != slot || r.SlotsBefore-r.SlotsAfter != 1 || r.TimeAfter-r.TimeBefore != 600 {
			t.Fatalf("cast receipt %+v", r)
		}
		return r.PrivateSanctum
	}
	beginDay := func(day int) {
		f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second)VALUES($1,$2,8,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=8,minute=0,second=0`, f.campaign, day)
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil))
	}
	stage()
	f.refused(castIntent(expand, 4), "level 5 or higher paid slot")
	if p := f.cast(expand, 6); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "300-foot cube") || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-6", Amount: 1}) {
		t.Fatalf("upcast preview %+v", p)
	}
	large := finish(expand, 6, true)
	if large.Cube.Side != 300 || !large.Expanded || !slices.Equal(large.Cube.Opposite(), []int{250, 190, 313}) || large.Days != 1 {
		t.Fatalf("upcast %+v", large)
	}
	for k := 0; k < 2; k++ {
		if w := finish(spell, 4, false); w.Cube.Side != 100 || w.Days != 1 || w.Permanent {
			t.Fatalf("same day counted twice %+v", w)
		}
	}
	beginDay(2)
	if w := finish(spell, 5, false); w.Cube.Side != 100 || w.Expanded || w.Days != 2 {
		t.Fatalf("optional expansion or next day %+v", w)
	}
	beginDay(4)
	if w := finish(spell, 4, false); w.Days != 1 {
		t.Fatalf("skipped day retained a streak %+v", w)
	}
	var final *srd521.SanctumWard
	for day := 2; day <= srd521.PrivateSanctumPermanentDays; day++ {
		beginDay(day + 3)
		final = finish(spell, 4, day == srd521.PrivateSanctumPermanentDays)
		if final.Days != day || final.Permanent != (day == 365) || !final.Live(f.clock()) || final.Permanent && final.ExpiresAt != 0 {
			t.Fatalf("day %d %+v", day, final)
		}
	}
	beginDay(999)
	status := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(spell+":"+srd521.PrivateSanctumStatus, 0), placement.Point)))
	if status.PrivateSanctum.Cast != final.Cast || !status.PrivateSanctum.Live(f.clock()) || !strings.Contains(status.Reason, "lasts until dispelled") {
		t.Fatalf("later status %+v", status)
	}
	// The prior separately paid 300-foot footprint was never extended by the
	// 365 casts of the 100-foot footprint.
	var stats []byte
	f.must(testPool.QueryRow(t.Context(), `SELECT stats FROM player_characters WHERE campaign_id=$1 AND id=$2`, f.campaign, f.actor).Scan(&stats))
	raw, err := game.ReadSanctumWards(stats)
	f.must(err)
	sibling, ok := raw[large.Cube.Footprint()]
	if !ok || sibling.Days != 1 || sibling.Cast != large.Cast || sibling.Live(f.clock()) {
		t.Fatalf("unrelated upcast altered %+v", sibling)
	}
}
