//go:build integration

package handlers_test

import (
	"io"
	"net/http"
	"net/http/httptest"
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

func TestIntegrationRangerMessage(t *testing.T) {
	e := newRangerEnv(t, "Private Message", srd521.MessageSpell)
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira}, faces: &fallFaces{}}
	en := f.featureEngine()
	const whisper = "Watch the western stair."
	const reply = "I heard you at the west stair."
	id := e.creature("Known receiver", 44, 120, "total")
	other := e.creature("Another known creature", 44, 120, "total")
	route := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Logger: logger, Engine: en}
		character := &handlers.CharacterHandlers{Queries: q, Logger: logger}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			rr := c.CampaignRoutes(r)
			rr.Put("/character/spell-message", handlers.AnyRulesWrite, a.SpellMessage)
			rr.Get("/character", character.GetCharacter)
			rr.Get("/action", a.GetActionReceipt)
		})
		return r
	}
	client, foreign := route(testUserID), route(uuid.New())
	httpCall := func(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRecorder()
		router.ServeHTTP(r, httptest.NewRequest(method, "/campaigns/"+e.campaign.String()+path, strings.NewReader(body)))
		return r
	}
	call := func(router http.Handler, mode string, p game.MessagePathInput, cast, target uuid.UUID, text string) *httptest.ResponseRecorder {
		args := map[string]any{"actor_id": e.mira, "mode": mode}
		if mode == "path" {
			args["path"] = p
		}
		if cast != uuid.Nil {
			args["cast_id"] = cast
		}
		if target != uuid.Nil {
			args["recipient_id"] = target
		}
		if text != "" {
			args["text"] = text
		}
		return httpCall(router, "PUT", "/character/spell-message", e.encode(args))
	}
	distance, inches, silence, familiar, beyond := 120, 11, false, true, true
	path := game.MessagePathInput{Recipient: id, Distance: &distance, Silence: &silence, Barrier: "metal", Inches: &inches, Familiar: &familiar, KnownBeyond: &beyond}
	stage := func() {
		if rec := call(client, "path", path, uuid.Nil, uuid.Nil, ""); rec.Code != 204 {
			t.Fatalf("path %d %s", rec.Code, rec.Body)
		}
		if rec := call(client, "draft", path, uuid.Nil, uuid.Nil, whisper); rec.Code != 204 {
			t.Fatalf("draft %d %s", rec.Code, rec.Body)
		}
	}
	for _, variant := range []string{"range", "silence", "stone", "metal", "wood", "lead", "not-familiar", "not-known"} {
		switch variant {
		case "range":
			distance = 121
		case "silence":
			silence = true
		case "stone", "metal", "wood":
			path.Barrier = variant
			inches = 12
		case "lead":
			path.Barrier = "lead"
			inches = 1
		case "not-familiar":
			familiar = false
		case "not-known":
			beyond = false
		}
		stage()
		f.refused(castIntent("message", 0), "No current authorized Message")
		distance, inches, silence, familiar, beyond = 120, 11, false, true, true
		path.Barrier = "metal"
	}
	if rec := call(foreign, "path", path, uuid.Nil, uuid.Nil, ""); rec.Code < 400 {
		t.Fatal("foreign path author")
	}
	stage()
	// No Verbal component. This disables that component without inventing
	// a Silence barrier for a cast whose path explicitly remains open.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','false') WHERE id=$1`, e.mira)
	p := f.cast("message", 0)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != id || p.Targets[0].DistanceFeet != nil || strings.Contains(e.encode(p), whisper) {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, id)
	if rec := call(client, "reply", path, req.ActionID, id, reply); rec.Code < 400 {
		t.Fatal("reply accepted before delivery")
	}
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.SlotLevel != 0 || r.SlotsBefore != r.SlotsAfter || r.After != nil {
		t.Fatalf("cantrip resources %+v", r)
	}
	for _, control := range []struct {
		router http.Handler
		target uuid.UUID
	}{{foreign, id}, {client, other}} {
		if rec := call(control.router, "received", path, req.ActionID, control.target, ""); rec.Code < 400 || strings.Contains(rec.Body.String(), whisper) {
			t.Fatalf("foreign delivery %+v", rec)
		}
	}
	if rec := call(client, "received", path, req.ActionID, id, ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), whisper) {
		t.Fatalf("recipient delivery %d %s", rec.Code, rec.Body)
	}
	if rec := call(client, "reply", path, req.ActionID, id, reply); rec.Code != 200 {
		t.Fatalf("actual reply %d %s", rec.Code, rec.Body)
	}
	check := f.cast("message:read-reply", 0)
	if !check.Available || len(check.Costs) != 0 || strings.Contains(e.encode(check), reply) {
		t.Fatalf("reply preview %+v", check)
	}
	response := f.request(check, e.mira)
	recorded := f.roll(response)
	f.replays(response, recorded)
	if rec := httpCall(client, "GET", "/action?action_id="+response.ActionID.String(), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), reply) {
		t.Fatalf("owner receipt %d %s", rec.Code, rec.Body)
	}
	if rec := httpCall(client, "GET", "/character", ""); strings.Contains(rec.Body.String(), reply) || strings.Contains(rec.Body.String(), whisper) {
		t.Fatal("raw stats leak")
	}
	if n := f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND ((llm_response||tool_calls::text) LIKE '%'||$2||'%' OR (llm_response||tool_calls::text) LIKE '%'||$3||'%')`, e.campaign, whisper, reply); n != 0 {
		t.Fatal("public history leak")
	}
	// A new delivery never inherits the previous receiver's reply. Its round
	// ends at the sixth actual campaign second.
	stage()
	next := f.request(f.cast("message", 0), id)
	f.roll(next)
	e.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,6)
 ON CONFLICT(campaign_id) DO UPDATE SET second=campaign_time.second+6`, e.campaign)
	if rec := call(client, "reply", path, next.ActionID, id, "Too late."); rec.Code < 400 {
		t.Fatal("reply accepted after one round")
	}
	f.refused(castIntent("message:read-reply", 0), "No private reply")
	stage()
	last := f.request(f.cast("message", 0), id)
	f.roll(last)
	dismiss := f.cast("message:dismiss-message", 0)
	if !dismiss.Available || len(dismiss.Costs) != 0 {
		t.Fatalf("dismiss %+v", dismiss)
	}
	d := f.request(dismiss, e.mira)
	delivery := f.roll(d)
	f.replays(d, delivery)
	if rec := call(client, "reply", path, last.ActionID, id, "Dismissed already."); rec.Code < 400 {
		t.Fatal("dismissed Message accepted a new reply")
	}

}
