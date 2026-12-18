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

func TestIntegrationWizardSending(t *testing.T) {
	f := newWizardCastTable(t, srd521.SendingSpell)
	en := f.featureEngine()
	var remote, witness uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO locations(campaign_id,name) VALUES($1,'Distant shore') RETURNING id`, f.campaign).Scan(&remote))
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,location_id,name,hp) VALUES($1,$2,'Firsthand witness',9) RETURNING id`, f.campaign, f.location()).Scan(&witness))
	f.spellRuled(witness)
	f.exec(`UPDATE session_logs SET npcs_involved=array_append(npcs_involved,$2) WHERE campaign_id=$1 AND turn_number=1`, f.campaign, witness)
	f.exec(`UPDATE npcs SET location_id=$2,properties=properties||jsonb_build_object('srd521_spell_target',(properties->'srd521_spell_target')||jsonb_build_object('location_id',$2::uuid,'distance_feet',900000,'line_of_sight',false,'cover','total')) WHERE id=$1`, f.target, remote)
	route := func(user uuid.UUID) http.Handler {
		q := statedb.New(testPool)
		logger := log.New(io.Discard)
		c := &handlers.CampaignHandlers{Queries: q, Logger: logger}
		a := &handlers.ActionHandlers{Queries: q, Engine: en, Logger: logger}
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			cr := c.CampaignRoutes(r)
			cr.Put("/character/spell-sending", handlers.AnyRulesWrite, a.SpellSending)
			cr.Get("/action", a.GetActionReceipt)
		})
		return r
	}
	client, foreign := route(testUserID), route(uuid.New())
	call := func(h http.Handler, mode string, args map[string]any) *httptest.ResponseRecorder {
		args["actor_id"] = f.actor
		args["mode"] = mode
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPut, "/campaigns/"+f.campaign.String()+"/character/spell-sending", strings.NewReader(string(encodeJSON(t, args)))))
		return rec
	}
	yes, no := true, false
	contact := game.SendingContact{Recipient: f.target, Met: &no, Witness: witness, WitnessMet: &yes, Described: &yes, SamePlane: &yes, Recognizes: &no}
	stage := func(text string) {
		if rr := call(client, "contact", map[string]any{"contact": contact}); rr.Code != 204 {
			t.Fatalf("contact %d %s", rr.Code, rr.Body)
		}
		if rr := call(client, "draft", map[string]any{"text": text}); rr.Code != 204 {
			t.Fatalf("draft %d %s", rr.Code, rr.Body)
		}
	}
	if rr := call(foreign, "contact", map[string]any{"contact": contact}); rr.Code < 400 {
		t.Fatal("foreign authored contact")
	}
	for _, v := range []struct{ witness, plane, description *bool }{{&no, &yes, &yes}, {&yes, nil, &yes}, {&yes, &yes, &no}} {
		c := contact
		c.WitnessMet = v.witness
		c.SamePlane = v.plane
		c.Described = v.description
		if rr := call(client, "contact", map[string]any{"contact": c}); rr.Code < 400 {
			t.Fatal("unverified contact authorized")
		}
	}
	whisper := strings.TrimSpace(strings.Repeat("Hush ", 25))
	reply := "I understand without a shared language."
	stage(whisper)
	if rr := call(client, "draft", map[string]any{"text": whisper + " threat"}); rr.Code < 400 {
		t.Fatal("allowed 26 words")
	}
	f.refused(castIntent(srd521.SendingSpell, 2), "level 3")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','false') WHERE id=$1`, f.actor)
	f.refused(castIntent(srd521.SendingSpell, 3), "verbal")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','true') WHERE id=$1`, f.actor)
	p := f.cast(srd521.SendingSpell, 3)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || p.Targets[0].DistanceFeet != nil || strings.Contains(string(encodeJSON(t, p)), whisper) {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, f.target)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.SlotsBefore-r.SlotsAfter != 1 || len(r.Dice) != 0 || r.After != nil || strings.Contains(result.Narrative, whisper) {
		t.Fatalf("slot/cost/privacy %+v", r)
	}
	args := func(target uuid.UUID, text string) map[string]any {
		a := map[string]any{"cast_id": req.ActionID, "recipient_id": target}
		if text != "" {
			a["text"] = text
		}
		return a
	}
	if rr := call(client, "received", args(f.target, "")); rr.Code != 200 || !strings.Contains(rr.Body.String(), whisper) || strings.Contains(rr.Body.String(), "perceived_sender") {
		t.Fatalf("read %d %s", rr.Code, rr.Body)
	}
	if rr := call(foreign, "received", args(f.target, "")); rr.Code < 400 || strings.Contains(rr.Body.String(), whisper) {
		t.Fatal("foreign read")
	}
	if rr := call(client, "reply", args(witness, reply)); rr.Code < 400 {
		t.Fatal("wrong receiver replied")
	}
	if rr := call(client, "reply", args(f.target, reply)); rr.Code != 200 {
		t.Fatalf("reply %d %s", rr.Code, rr.Body)
	}
	if rr := call(client, "reply", args(f.target, "mutation")); rr.Code < 400 {
		t.Fatal("reply replaced")
	}
	p = f.cast(srd521.SendingSpell+":read-reply", 0)
	if !p.Available || len(p.Costs) != 0 || strings.Contains(string(encodeJSON(t, p)), reply) {
		t.Fatalf("reply preview %+v", p)
	}
	read := f.request(p, f.actor)
	record := f.roll(read)
	f.replays(read, record)
	if !strings.Contains(record.Narrative, reply) || strings.Contains(f.characterBody(), whisper) || strings.Contains(f.characterBody(), reply) {
		t.Fatal("private receipt and character separation")
	}
	if n := f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND ((llm_response||tool_calls::text) LIKE '%'||$2||'%' OR (llm_response||tool_calls::text) LIKE '%'||$3||'%')`, f.campaign, whisper, reply); n != 0 {
		t.Fatal("public history leaked text")
	}
	contact = game.SendingContact{Recipient: f.target, Met: &yes, SamePlane: &yes, Recognizes: &yes}
	stage(whisper)
	req = f.request(f.cast(srd521.SendingSpell, 3), f.target)
	f.roll(req)
	if rr := call(client, "received", args(f.target, "")); rr.Code != 200 || !strings.Contains(rr.Body.String(), "perceived_sender") {
		t.Fatalf("recognized result %d %s", rr.Code, rr.Body)
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "intelligence"}), uuid.Nil), 20)
	if rr := call(client, "reply", args(f.target, reply)); rr.Code < 400 {
		t.Fatal("reply accepted after intervening action")
	}
	contact.SamePlane = &no
	stage(whisper)
	before := campaignSnapshot(t, f.campaign)
	p = f.cast(srd521.SendingSpell, 3)
	if !p.Available || strings.Contains(string(encodeJSON(t, p)), whisper) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("cross-plane preview %+v", p)
	}
	req = f.request(p, f.target)
	f.rollsBack(req, []int{1}, actionStages...)
	req, result = f.races(req, 1)
	f.replays(req, result)
	r = receiptAs[srd521.CohortCastReceipt](t, result)
	if r.SlotsBefore-r.SlotsAfter != 1 || len(r.Dice) != 1 || r.Dice[0] != 1 || !strings.Contains(result.Narrative, "did not reach") {
		t.Fatalf("failure %+v", r)
	}
	if rr := call(client, "received", args(f.target, "")); rr.Code < 400 || strings.Contains(rr.Body.String(), whisper) {
		t.Fatal("failed cast wrote a recipient envelope")
	}
	if n := f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response LIKE '%did not reach%' OR tool_calls::text LIKE '%did not reach%')`, f.campaign); n != 0 {
		t.Fatal("failed cast leaked private outcome")
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil))
	stage(whisper)
	req = f.request(f.cast(srd521.SendingSpell, 3), f.target)
	result = f.roll(req, 2)
	r = receiptAs[srd521.CohortCastReceipt](t, result)
	if r.SlotsBefore-r.SlotsAfter != 1 || len(r.Dice) != 1 || r.Dice[0] != 2 {
		t.Fatalf("first successful face %+v", r)
	}
	if rr := call(client, "received", args(f.target, "")); rr.Code != 200 || !strings.Contains(rr.Body.String(), whisper) {
		t.Fatal("successful cast failed to deliver")
	}

	if rr := call(foreign, "block", args(f.target, "")); rr.Code < 400 {
		t.Fatal("foreign controller blocked")
	}
	if rr := call(client, "block", args(witness, "")); rr.Code < 400 {
		t.Fatal("wrong recipient blocked")
	}
	started := f.clock()
	for k := 0; k < 2; k++ {
		if rr := call(client, "block", args(f.target, "")); rr.Code != 204 {
			t.Fatalf("block %d %s", rr.Code, rr.Body)
		}
	}
	setClock := func(seconds int) {
		f.exec(`UPDATE campaign_time SET day=1+($2::int/86400),hour=($2::int%86400)/3600,minute=($2::int%3600)/60,second=$2::int%60 WHERE campaign_id=$1`, f.campaign, seconds)
	}
	blocked := func(slot int) {
		stage(whisper)
		p = f.cast(srd521.SendingSpell, slot)
		if !p.Available || strings.Contains(strings.ToLower(string(encodeJSON(t, p))), "blocked") {
			t.Fatalf("revealed the block before payment %+v", p)
		}
		req = f.request(p, f.target)
		f.rollsBack(req, nil, actionStages...)
		req, result = f.races(req)
		f.replays(req, result)
		r = receiptAs[srd521.CohortCastReceipt](t, result)
		if len(r.Dice) != 0 || r.SlotsBefore-r.SlotsAfter != 1 || !strings.Contains(result.Narrative, "has blocked your Sending") {
			t.Fatalf("blocked result %+v", r)
		}
		if rr := call(client, "received", args(f.target, "")); rr.Code < 400 {
			t.Fatal("blocked cast delivered")
		}
		if rr := call(client, "block", args(f.target, "")); rr.Code < 400 {
			t.Fatal("failed delivery could block")
		}
	}
	blocked(3)
	setClock(started + srd521.SendingBlockSeconds - 1)
	blocked(3)
	original := contact
	contact = game.SendingContact{Recipient: witness, Met: &yes, SamePlane: &yes, Recognizes: &yes}
	stage(whisper)
	req = f.request(f.cast(srd521.SendingSpell, 4), witness)
	f.roll(req)
	if rr := call(client, "received", args(witness, "")); rr.Code != 200 {
		t.Fatalf("unrelated creature blocked: %d %s", rr.Code, rr.Body)
	}
	setClock(started + srd521.SendingBlockSeconds)
	contact = original
	stage(whisper)
	req = f.request(f.cast(srd521.SendingSpell, 4), f.target)
	result = f.roll(req, 20)
	r = receiptAs[srd521.CohortCastReceipt](t, result)
	if r.SlotsBefore-r.SlotsAfter != 1 || len(r.Dice) != 1 || r.Dice[0] != 20 {
		t.Fatalf("duration does not end at 8h %+v", r)
	}
	if rr := call(client, "received", args(f.target, "")); rr.Code != 200 {
		t.Fatalf("expiry prevented delivery: %d %s", rr.Code, rr.Body)
	}
	if n := f.number(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND (llm_response LIKE '%has blocked%' OR tool_calls::text LIKE '%has blocked%')`, f.campaign); n != 0 {
		t.Fatal("block leaked to public history")
	}

}
