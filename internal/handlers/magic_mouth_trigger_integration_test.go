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

func TestIntegrationMagicMouthObservedTrigger(t *testing.T) {
	f := newWizardCastTable(t, srd521.MagicMouthSpell)
	en := f.featureEngine()
	const message = "PRIVATE signal: depart the west gate."
	const criterion = "PRIVATE criterion: watched silver bell rings."
	yes, no := true, false
	tree := func(name, id string, gp int) uuid.UUID {
		var item uuid.UUID
		props := map[string]any{"srd521_id": id, "value_gp": gp}
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,$3,'misc','common',1,$4::jsonb) RETURNING id`, f.campaign, f.actor, name, encodeJSON(t, props)).Scan(&item))
		return item
	}
	mouth := tree("Wooden mask", "mask", 0)
	plain := tree("Glass bell", "bell", 0)
	implant := func(object uuid.UUID, sense string, repeat, mouthlike bool) uuid.UUID {
		_ = tree("Jade dust", "jade-dust", 10)
		dist := 12
		d := srd521.MagicMouthDeclaration{Profile: "magic-mouth-declaration-v1", Location: f.location(), Object: object, Distance: &dist, Visible: &yes, CarriedByOther: &no, Spoken: &yes, Message: message, DeliverySeconds: 9, TriggerSense: sense, Trigger: criterion, Repeat: &repeat, Playback: &srd521.MagicMouthVoice{Volume: "a low speaking voice", MouthLike: &mouthlike}}
		f.must(en.SetMagicMouthRuling(t.Context(), f.campaign, testUserID, f.actor, d))
		req := f.request(f.cast(srd521.MagicMouthSpell, 2), object)
		r := receiptAs[srd521.CohortCastReceipt](t, f.roll(req))
		if r.SlotsBefore-r.SlotsAfter != 1 || r.MagicMouth.CastID != req.ActionID || r.TimeAfter-r.TimeBefore != 60 {
			t.Fatalf("native mark %+v", r)
		}
		return req.ActionID
	}
	repeated := implant(mouth, "audible", true, true)
	oneOff := implant(plain, "visual", false, false)
	route := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(user).Authenticate)
		router.Route("/campaigns/{id}", func(r chi.Router) {
			routes := c.CampaignRoutes(r)
			routes.Put("/character/magic-mouth-trigger", handlers.AnyRulesWrite, a.SetMagicMouthObservation)
			routes.Get("/action", a.GetActionReceipt)
		})
		return router
	}
	client, foreign := route(testUserID), route(uuid.New())
	call := func(h http.Handler, o srd521.MagicMouthObservation) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodPut, "/campaigns/"+f.campaign.String()+"/character/magic-mouth-trigger", strings.NewReader(string(encodeJSON(t, map[string]any{"actor_id": f.actor, "observation": o})))))
		return rr
	}
	stage := func(o srd521.MagicMouthObservation) {
		if rr := call(client, o); rr.Code != 204 {
			t.Fatalf("stage %d %s", rr.Code, rr.Body)
		}
	}
	o := srd521.MagicMouthObservation{Event: uuid.New(), Cast: repeated, Object: mouth, Sense: "audible", Distance: new(int), Perceived: &yes, Matches: &yes, Heard: &yes}
	*o.Distance = 30
	entry := srd521.MagicMouthSpell + ":" + srd521.MagicMouthTrigger
	if rr := call(foreign, o); rr.Code < 400 {
		t.Fatal("foreign observation")
	}
	wrong := o
	wrong.Cast = uuid.New()
	if rr := call(client, wrong); rr.Code < 400 {
		t.Fatal("invented mark")
	}
	wrong = o
	wrong.Object = plain
	if rr := call(client, wrong); rr.Code < 400 {
		t.Fatal("wrong actual object")
	}
	notDistance := 31
	for _, bad := range []srd521.MagicMouthObservation{
		{Event: o.Event, Cast: repeated, Object: mouth, Sense: "audible", Distance: &notDistance, Perceived: &yes, Matches: &yes, Heard: &yes},
		{Event: o.Event, Cast: repeated, Object: mouth, Sense: "visual", Distance: o.Distance, Perceived: &yes, Matches: &yes, Heard: &yes},
		{Event: o.Event, Cast: repeated, Object: mouth, Sense: "audible", Distance: o.Distance, Perceived: &no, Matches: &yes, Heard: &yes},
		{Event: o.Event, Cast: repeated, Object: mouth, Sense: "audible", Distance: o.Distance, Perceived: &yes, Matches: &no, Heard: &yes},
	} {
		stage(bad)
		f.refused(castIntent(entry, 0), "No current supported Magic Mouth trigger")
	}
	stage(o)
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "intelligence"}), uuid.Nil), 17)
	f.refused(castIntent(entry, 0), "No current supported Magic Mouth trigger")
	stage(o)
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(entry, 0)
	if !p.Available || len(p.Costs) != 0 || len(p.Targets) != 1 || p.Targets[0].ID != mouth || strings.Contains(string(encodeJSON(t, p)), message) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	f.refused(castIntent(entry, 2), "spends no slot")
	req := f.request(p, mouth)
	f.rollsBack(req, nil, append(actionStages, [2]string{"items", "UPDATE"})...)
	req, result := f.races(req)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	a := r.MouthPlayback
	if a == nil || a.Cast != repeated || a.Event != o.Event || !a.Recited || a.Ended || a.Message != message || a.Voice != f.actor.String() || a.Volume != "a low speaking voice" || !strings.Contains(a.Position, "object’s mouth") || a.Seconds != 9 || r.SlotsAfter != r.SlotsBefore || r.TimeBefore != r.TimeAfter {
		t.Fatalf("recitation %+v", r)
	}
	stage(o)
	f.refused(castIntent(entry, 0), "No current supported Magic Mouth trigger")
	o.Event, o.Heard = uuid.New(), &no
	stage(o)
	r = receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(entry, 0), mouth)))
	if r.MouthPlayback == nil || r.MouthPlayback.Ended || r.MouthPlayback.Event != o.Event || r.MouthPlayback.Message != "" || strings.Contains(r.Reason, message) {
		t.Fatal("distinct occurrence did not repeat")
	}
	o.Event, o.Cast, o.Object, o.Sense, o.Heard = uuid.New(), oneOff, plain, "visual", &yes
	stage(o)
	r = receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(entry, 0), plain)))
	if r.MouthPlayback == nil || !r.MouthPlayback.Recited || !r.MouthPlayback.Ended || r.MouthPlayback.Message != message || r.MouthPlayback.Position != "on the marked object" {
		t.Fatal("one-shot did not speak from the simple object or failed to retire")
	}
	o.Event = uuid.New()
	if rr := call(client, o); rr.Code < 400 {
		t.Fatal("spent one-shot armed again")
	}
	if n := f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND ((llm_response||tool_calls::text) LIKE '%'||$2||'%' OR (llm_response||tool_calls::text) LIKE '%'||$3||'%')`, f.campaign, message, criterion); n != 0 {
		t.Fatal("private observations leaked")
	}
	got := httptest.NewRecorder()
	client.ServeHTTP(got, httptest.NewRequest(http.MethodGet, "/campaigns/"+f.campaign.String()+"/action?action_id="+req.ActionID.String(), nil))
	if got.Code != 200 || !strings.Contains(got.Body.String(), message) {
		t.Fatalf("reconnect %d %s", got.Code, got.Body)
	}
	got = httptest.NewRecorder()
	foreign.ServeHTTP(got, httptest.NewRequest(http.MethodGet, "/campaigns/"+f.campaign.String()+"/action?action_id="+req.ActionID.String(), nil))
	if strings.Contains(got.Body.String(), message) {
		t.Fatal("foreign private receipt")
	}
}
