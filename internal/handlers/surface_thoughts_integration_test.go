//go:build integration

package handlers_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationDetectSurfaceThoughts(t *testing.T) {
	f := newCoverage5Table(t, "detect-thoughts")
	pouch := f.pouch(1)
	id := f.target
	sense := map[string]any{"profile": "sense-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 30, "direction": "east", "barrier": "wood:1", "sense": "thoughts", "kind": "telepathy"}
	f.exec(`UPDATE npcs SET name='PRIVATE HIDDEN WITNESS',properties=jsonb_set(properties,'{srd521_sense}',$2::jsonb) WHERE id=$1`, id, encodeJSON(t, sense))
	f.spellRuled(id)
	cover := func() {
		f.exec(`UPDATE npcs SET properties=jsonb_set(jsonb_set(properties,'{srd521_spell_target,line_of_sight}','false'),'{srd521_spell_target,cover}','"total"') WHERE id=$1`, id)
	}
	en := f.featureEngine()
	routeFor := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		campaign := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		action := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		character := &handlers.CharacterHandlers{Queries: q, Logger: logger}
		routes := chi.NewRouter()
		routes.Use(auth.NewNoOpMiddleware(user).Authenticate)
		routes.Route("/campaigns/{id}", func(r chi.Router) {
			routes := campaign.CampaignRoutes(r)
			routes.Put("/character/surface-thought", handlers.AnyRulesWrite, action.SetSurfaceThought)
			routes.Get("/character", character.GetCharacter)
			routes.Get("/action", action.GetActionReceipt)
		})
		return routes
	}
	client, foreign := routeFor(testUserID), routeFor(uuid.New())
	const secret = "The red pennant is the signal."
	entry := "detect-thoughts:read"
	again := "detect-thoughts:read-again"
	call := func(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return rec
	}
	author := func(text string) {
		raw := encodeJSON(t, map[string]any{"actor_id": f.actor, "ruling": game.SurfaceThoughtRuling{Target: id, Text: text}})
		if rec := call(foreign, "PUT", "/character/surface-thought", string(raw)); rec.Code < 400 {
			t.Fatal("foreign author")
		}
		if rec := call(client, "PUT", "/character/surface-thought", string(raw)); rec.Code != 204 {
			t.Fatalf("GM route %d %s", rec.Code, rec.Body)
		}
	}
	author("Older thought that must not be revealed.")
	p := f.cast(entry, 2)
	if !p.Available || len(p.Targets) != 1 {
		t.Fatalf("visible initial cast %+v", p)
	}
	obsolete := f.request(p, p.Targets[0].ID)
	author(secret)
	if _, err := en.ConfirmAction(context.Background(), f.campaign, obsolete); err == nil {
		t.Fatal("obsolete thought preview accepted")
	}
	p = f.cast(entry, 2)
	request := f.request(p, p.Targets[0].ID)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(r.Results) != 1 || r.Results[0].Outcome != secret || r.After == nil || r.SlotLevel != 2 {
		t.Fatalf("initial read %+v", r)
	}
	if n := f.number(`SELECT (properties->>'srd521_cp')::int FROM items WHERE id=$1`, pouch); n != 1 {
		t.Fatal("material was consumed")
	}
	cover()
	f.refused(castIntent(again, 0), "No current surface thought")
	f.roll(f.request(f.cast("detect-thoughts:sense", 0), f.actor))
	p = f.cast(again, 0)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID == id || p.Targets[0].Label != "Previously sensed thoughts" || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "magic-action", Amount: 1}}) {
		t.Fatalf("covered target %+v", p)
	}
	for _, s := range []string{secret, id.String(), "PRIVATE HIDDEN WITNESS"} {
		if strings.Contains(string(encodeJSON(t, p)), s) {
			t.Fatalf("preview disclosed %q", s)
		}
	}
	bad := f.request(p, id)
	if _, err := en.ConfirmAction(context.Background(), f.campaign, bad); err == nil {
		t.Fatal("raw hidden identity was accepted")
	}
	request = f.request(p, p.Targets[0].ID)
	f.rollsBack(request, nil, actionStages...)
	request, result = f.races(request)
	f.replays(request, result)
	r = receiptAs[srd521.CohortCastReceipt](t, result)
	if r.SlotLevel != 0 || r.Results[0].Outcome != secret || r.Results[0].TargetID != "" || !slices.Equal(f.ledger().SlotsSpent, []int{0, 1}) {
		t.Fatalf("covered read %+v", r)
	}
	receiptPath := "/action?action_id=" + request.ActionID.String()
	if rec := call(client, "GET", receiptPath, ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), secret) {
		t.Fatalf("private receipt %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", receiptPath, ""); rec.Code < 400 || strings.Contains(rec.Body.String(), secret) {
		t.Fatal("foreign receipt disclosed")
	}
	for _, rec := range []*httptest.ResponseRecorder{call(client, "GET", "/character", "")} {
		if strings.Contains(rec.Body.String(), secret) {
			t.Fatal("private data escaped receipt")
		}
	}
	if n := f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response LIKE '%'||$2||'%' OR tool_calls::text LIKE '%'||$2||'%')`, f.campaign, secret); n != 0 {
		t.Fatal("public history exposed thought")
	}
	for _, pair := range [][2]string{{"distance_feet", "31"}, {"kind", "\"none\""}, {"barrier", "\"metal:1\""}} {
		f.exec(`UPDATE npcs SET properties=jsonb_set(properties,ARRAY['srd521_sense',$2],$3::jsonb) WHERE id=$1`, id, pair[0], pair[1])
		f.refused(castIntent(again, 0), "No current surface thought")
		f.exec(`UPDATE npcs SET properties=jsonb_set(properties,ARRAY['srd521_sense',$2],$3::jsonb) WHERE id=$1`, id, pair[0], map[string]string{"distance_feet": "30", "kind": "\"telepathy\"", "barrier": "\"wood:1\""}[pair[0]])
	}
	// A prior text ruling is not a current thought even while the same
	// concentration and contact are still alive. The GM may author it anew.
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,1)
 ON CONFLICT(campaign_id) DO UPDATE SET second=campaign_time.second+1`, f.campaign)
	f.refused(castIntent(again, 0), "No current surface thought")
	author(secret)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	author(secret)
	p = f.cast(again, 0)
	request = f.request(p, p.Targets[0].ID)
	f.roll(request)
	if f.encounter().Budget.Action {
		t.Fatal("Read Thoughts did not spend the Magic action")
	}
	f.refused(castIntent(again, 0), "no eligible action remains")
	f.endConcentration()
	f.refused(castIntent(again, 0), "concentration is required")
}
