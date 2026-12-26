//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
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
	"sync"
	"testing"
)

func TestIntegrationCommuneNature(t *testing.T) {
	e := newRangerEnv(t, "Nature ruling", "commune-with-nature")
	ctx := context.Background()
	choice := "commune-with-nature:settlements,creature,water"
	ritual := "commune-with-nature:ritual-settlements,creature,water"
	if p := e.prepare(e.spell(ritual, 0)); p.Available {
		t.Fatal("below own class threshold")
	}
	e.exec(`UPDATE player_characters SET level=17,hp=140,max_hp=140,experience=225000,stats=jsonb_set(jsonb_set(stats,'{srd521,hit_dice}', '17'),'{srd521,casting,spell_cohort,slots}','[4,3,3,3,1,0,0,0,0]') WHERE id=$1`, e.mira)
	e.unavailable(choice, 5, "sk the storyteller")
	e.unavailable("commune-with-nature", 0, "Choose exactly three distinct categories")
	e.unavailable("commune-with-nature:settlements,creature,water,plant", 5, "Choose")
	d := 300
	cr := 10
	r := srd521.NatureRuling{Profile: srd521.CommuneNatureProfile, Location: e.location.String(), Terrain: "natural-underground", Facts: map[string][]srd521.NatureFact{"settlements": {{Text: "Secret hill gate", Distance: &d}}, "creature": {{Text: "Secret fey den", Distance: &d, CR: &cr, CreatureType: "fey"}}, "water": {}, "plant": {{Text: "PRIVATE OTHER FACT"}}}}
	en := e.engine()
	if err := en.SetNatureRuling(ctx, e.campaign, uuid.New(), e.mira, r); err == nil {
		t.Fatal("foreign author")
	}
	cr = 9
	if err := en.SetNatureRuling(ctx, e.campaign, testUserID, e.mira, r); err == nil {
		t.Fatal("invalid CR ruling accepted")
	}
	cr = 10
	routerFor := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		owner := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Engine: en, Queries: q, Logger: logger}
		character := &handlers.CharacterHandlers{Queries: q, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := owner.CampaignRoutes(r)
			routes.Put("/character/commune-nature", handlers.AnyRulesWrite, action.SetNatureRuling)
			routes.Get("/character", character.GetCharacter)
			routes.Get("/action", action.GetActionReceipt)
		})
		return router
	}
	base := "/campaigns/" + e.campaign.String()
	client, foreign := routerFor(testUserID), routerFor(uuid.New())
	body, _ := json.Marshal(map[string]any{"actor_id": e.mira, "ruling": r})
	call := func(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, base+path, strings.NewReader(body)))
		return rec
	}
	if rec := call(foreign, "PUT", "/character/commune-nature", string(body)); rec.Code < 400 {
		t.Fatal("foreign HTTP author")
	}
	if rec := call(client, "PUT", "/character/commune-nature", string(body)); rec.Code != 204 {
		t.Fatalf("owner author: %d %s", rec.Code, rec.Body)
	}
	if rec := call(client, "GET", "/character", ""); rec.Code != 200 || strings.Contains(rec.Body.String(), "Secret") || strings.Contains(rec.Body.String(), "PRIVATE OTHER") {
		t.Fatalf("character leaked: %d %s", rec.Code, rec.Body)
	}
	before := campaignSnapshot(t, e.campaign)
	preview := e.prepare(e.spell(choice, 5))
	raw, _ := json.Marshal(preview)
	if !preview.Available || strings.Contains(string(raw), "Secret") || strings.Contains(string(raw), "PRIVATE OTHER") || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview leaked/mutated: %s", raw)
	}
	req := e.request(e.spell(choice, 5), e.mira)
	// Revision covers ruling changes.
	r.Facts["settlements"][0].Text = "Updated hill gate"
	e.must(en.SetNatureRuling(ctx, e.campaign, testUserID, e.mira, r))
	if _, err := en.ConfirmAction(ctx, e.campaign, req); err == nil {
		t.Fatal("stale ruling accepted")
	}
	req = e.request(e.spell(choice, 5), e.mira)
	snap := campaignSnapshot(t, e.campaign)
	restore := rejectHistory(t, "Commune with Nature confirmed.")
	_, err := en.ConfirmAction(ctx, e.campaign, req)
	restore()
	if err == nil || campaignSnapshot(t, e.campaign) != snap {
		t.Fatalf("failed history did not roll back: %v", err)
	}
	// Concurrent requests share one revision.
	other := req
	other.ActionID = uuid.New()
	var wg sync.WaitGroup
	wg.Add(2)
	results := make(chan *engine.TurnResult, 2)
	for _, request := range []engine.PreparedAction{req, other} {
		go func(request engine.PreparedAction) {
			defer wg.Done()
			result, err := e.engine().ConfirmAction(ctx, e.campaign, request)
			if err == nil {
				results <- result
			}
		}(request)
	}
	wg.Wait()
	close(results)
	if len(results) != 1 {
		t.Fatalf("race commits %d", len(results))
	}
	cast := <-results
	if cast == nil {
		t.Fatal("no receipt")
	}
	if cast.ActionID == other.ActionID {
		req = other
	}
	if rec := call(client, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Updated hill gate") || strings.Contains(rec.Body.String(), "PRIVATE OTHER") {
		t.Fatalf("private receipt: %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code < 400 || strings.Contains(rec.Body.String(), "Updated hill gate") {
		t.Fatal("foreign receipt exposed")
	}
	if !sameTurnResult(cast, e.confirm(req)) {
		t.Fatal("replay changed")
	}
	receipt := receiptAs[srd521.CohortCastReceipt](t, cast)
	encoded, _ := json.Marshal(receipt)
	if receipt.SlotsAfter != receipt.SlotsBefore-1 || receipt.TimeAfter-receipt.TimeBefore != 60 || len(receipt.Results) != 3 || !strings.Contains(string(encoded), "Updated hill gate") || strings.Contains(string(encoded), "PRIVATE OTHER") {
		t.Fatalf("receipt: %s", encoded)
	}
	if history := e.scalar(`SELECT string_agg(llm_response||COALESCE(tool_calls::text,''),' ') FROM session_logs WHERE campaign_id=$1`, e.campaign); strings.Contains(history, "hill gate") || strings.Contains(history, "fey den") || strings.Contains(history, "PRIVATE OTHER") {
		t.Fatalf("public leaked %s", history)
	}
	ritualReceipt := e.cast(ritual, 0, e.mira)
	if ritualReceipt.TimeAfter-ritualReceipt.TimeBefore != 660 || ritualReceipt.SlotsAfter != ritualReceipt.SlotsBefore || len(ritualReceipt.Results) != 3 {
		t.Fatalf("Ritual: %+v", ritualReceipt)
	}
	r.Facts = map[string][]srd521.NatureFact{}
	r.Terrain = "constructed"
	e.must(en.SetNatureRuling(ctx, e.campaign, testUserID, e.mira, r))
	no := e.cast(ritual, 0, e.mira)
	if len(no.Results) != 1 || !strings.Contains(no.Results[0].Outcome, "construction") {
		t.Fatalf("constructed: %+v", no)
	}
}
