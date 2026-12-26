//go:build integration

package handlers_test

import (
	"context"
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

func TestIntegrationScryingCreatureSave(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{}, srd521.ScryingSpell)
	ctx := context.Background()
	en := f.featureEngine()
	intent := castIntent(srd521.ScryingSpell, 5)
	f.openFoe()
	f.spellRuled(f.target)
	f.refused(intent, "1,000 GP or more")
	var remote uuid.UUID
	f.must(testPool.QueryRow(ctx, "INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'PRIVATE REMOTE SCENE','room') RETURNING id", f.campaign).Scan(&remote))
	f.exec("UPDATE npcs SET location_id=$2 WHERE id=$1", f.target, remote)
	yes, no := true, false
	r := srd521.ScryingRuling{Profile: "scrying-subject-v1", CasterLocation: f.location(), Target: f.target, TargetLocation: remote, SamePlane: &yes, Knowledge: "secondhand", Connection: "none"}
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
			routes.Put("/character/scrying", handlers.AnyRulesWrite, action.SetScryingRuling)
			routes.Get("/character", character.GetCharacter)
			routes.Get("/action", action.GetActionReceipt)
		})
		return router
	}
	owner, foreign := routerFor(testUserID), routerFor(uuid.New())
	call := func(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/campaigns/"+f.campaign.String()+path, strings.NewReader(body)))
		return rec
	}
	raw, _ := json.Marshal(map[string]any{"actor_id": f.actor, "ruling": r})
	if rec := call(foreign, "PUT", "/character/scrying", string(raw)); rec.Code < 400 {
		t.Fatal("foreign GM ruling")
	}
	if rec := call(owner, "PUT", "/character/scrying", string(raw)); rec.Code != 204 {
		t.Fatalf("owner ruling %d %s", rec.Code, rec.Body)
	}
	f.refused(intent, "1,000 GP or more")
	item := func(name, id string, q, gp int) uuid.UUID {
		props := map[string]any{"srd521_id": id, "value_gp": gp}
		var key uuid.UUID
		f.must(testPool.QueryRow(ctx, "INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,$3,'misc','common',$4,$5::jsonb) RETURNING id", f.campaign, f.actor, name, q, encodeJSON(t, props)).Scan(&key))
		return key
	}
	item("cheap mirror", "mirror", 1, 999)
	item("stack of foci", "crystal-ball", 2, 1000)
	f.refused(intent, "1,000 GP or more")
	focus := item("retained crystal ball", "crystal-ball", 1, 1000)
	hair := item("known physical lock of hair", "scrying-body-part", 1, 0)
	bad := r
	bad.SamePlane = &no
	f.must(en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, bad))
	f.refused(intent, "ask the storyteller")
	bad = r
	bad.TargetLocation = f.location()
	if en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
		t.Fatal("stale target site")
	}
	bad = r
	bad.Knowledge = "guess"
	if en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
		t.Fatal("guessed knowledge")
	}
	bad = r
	bad.Connection = "body-part"
	bad.ConnectionItem = uuid.New()
	if en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, bad) == nil {
		t.Fatal("fabricated physical item")
	}
	f.must(en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, r))
	p := f.previewIntent(intent)
	encoded, _ := json.Marshal(p)
	if !p.Available || strings.Contains(string(encoded), remote.String()) || strings.Contains(string(encoded), "secondhand") || strings.Contains(string(encoded), "PRIVATE REMOTE") {
		t.Fatalf("private preview %s", encoded)
	}
	req := f.request(p, f.actor)
	changed := r
	changed.Knowledge = "firsthand"
	f.must(en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, changed))
	if _, err := en.ConfirmAction(ctx, f.campaign, req); err == nil {
		t.Fatal("stale knowledge")
	}
	f.must(en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, r))
	req = f.request(f.previewIntent(intent), f.actor)
	f.rollsBack(req, []int{10}, actionStages...)
	req, turn := f.races(req, 10)
	f.replays(req, turn)
	got := receiptAs[srd521.CohortCastReceipt](t, turn)
	if got.Scrying == nil || got.Scrying.SensorPending || got.After != nil || got.TimeAfter-got.TimeBefore != 600 || got.SlotsBefore != got.SlotsAfter+1 || !strings.Contains(got.Scrying.Outcome, "24 hours") {
		t.Fatalf("success %+v", got)
	}
	var stats []byte
	f.must(testPool.QueryRow(ctx, "SELECT stats FROM player_characters WHERE id=$1", f.actor).Scan(&stats))
	attempts, e := srd521.DecodeScryingAttempts(stats)
	f.must(e)
	if len(attempts) != 1 || attempts[0].Modifier != 5 || attempts[0].Save.Die != 10 || attempts[0].Save.Total != 16 || !attempts[0].Save.Success {
		t.Fatalf("private save %+v", attempts)
	}
	f.refused(intent, "ask the storyteller")
	// Cooldown is the particular caster/target pair: another actual known
	// creature with its own authorized same-plane facts is not blocked.
	var other uuid.UUID
	f.must(testPool.QueryRow(ctx, "INSERT INTO npcs(campaign_id,name,hp,location_id) VALUES($1,'Second known subject',100,$2) RETURNING id", f.campaign, remote).Scan(&other))
	f.exec("INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1::uuid,COALESCE(MAX(turn_number),0)+1,'Learn of subject','game_action','A second subject is known.',$2::uuid[] FROM session_logs WHERE campaign_id=$1", f.campaign, []uuid.UUID{other})
	f.spellRuled(other)
	another := r
	another.Target = other
	another.Connection = "possession"
	another.ConnectionItem = focus
	f.must(en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, another))
	if p := f.previewIntent(intent); !p.Available {
		t.Fatal("unrelated target acquired cooldown", p.Reason)
	}
	f.must(en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, r))
	f.refused(intent, "ask the storyteller")
	setClock := func(at int) {
		f.exec("UPDATE campaign_time SET day=$2,hour=$3,minute=$4,second=$5 WHERE campaign_id=$1", f.campaign, at/86400+1, (at/3600)%24, (at/60)%60, at%60)
	}
	setClock(got.TimeAfter + 86399)
	f.refused(intent, "ask the storyteller")
	setClock(got.TimeAfter + 86400)
	r.Knowledge = "extensive"
	r.Connection = "body-part"
	r.ConnectionItem = hair
	f.must(en.SetScryingRuling(ctx, f.campaign, testUserID, f.actor, r))
	req = f.request(f.previewIntent(intent), f.actor)
	f.rollsBack(req, []int{20}, actionStages...)
	req, turn = f.races(req, 20)
	f.replays(req, turn)
	failure := receiptAs[srd521.CohortCastReceipt](t, turn)
	if failure.Scrying == nil || !failure.Scrying.SensorPending || failure.After == nil || failure.After.Spell != srd521.ScryingSpell || failure.After.ExpiresAt-failure.After.StartedAt != 600 || len(failure.After.RecipientIDs) != 0 || failure.After.RecipientID != "" {
		t.Fatalf("pending only %+v", failure)
	}
	f.must(testPool.QueryRow(ctx, "SELECT stats FROM player_characters WHERE id=$1", f.actor).Scan(&stats))
	attempts, e = srd521.DecodeScryingAttempts(stats)
	f.must(e)
	if len(attempts) != 2 || attempts[1].Modifier != -15 || attempts[1].Save.Die != 20 || attempts[1].Save.Total != 6 || attempts[1].Save.Success {
		t.Fatalf("private failure %+v", attempts)
	}
	for _, id := range []uuid.UUID{focus, hair} {
		if f.number("SELECT quantity FROM items WHERE id=$1", id) != 1 {
			t.Fatal("retained physical component consumed")
		}
	}
	if rec := call(owner, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code != 200 || !strings.Contains(rec.Body.String(), "Edda records the spell and its Concentration") || strings.Contains(rec.Body.String(), remote.String()) || strings.Contains(rec.Body.String(), "private_save") || strings.Contains(rec.Body.String(), f.target.String()) {
		t.Fatalf("private receipt %d %s", rec.Code, rec.Body)
	}
	if rec := call(foreign, "GET", "/action?action_id="+req.ActionID.String(), ""); rec.Code < 400 || strings.Contains(rec.Body.String(), "Edda records the spell and its Concentration") {
		t.Fatal("foreign receipt")
	}
	if rec := call(owner, "GET", "/character", ""); rec.Code != 200 || strings.Contains(rec.Body.String(), "srd521_scrying") || strings.Contains(rec.Body.String(), remote.String()) {
		t.Fatalf("sheet leakage %d %s", rec.Code, rec.Body)
	}
	var history string
	f.must(testPool.QueryRow(ctx, "SELECT COALESCE(string_agg(llm_response||COALESCE(tool_calls::text,''),' '),'') FROM session_logs WHERE campaign_id=$1", f.campaign).Scan(&history))
	if strings.Contains(history, remote.String()) || strings.Contains(history, "private_save") || strings.Contains(history, "Edda records the spell and its Concentration") {
		t.Fatalf("public private save leak %s", history)
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.EndConcentration}), uuid.Nil))
	if f.sheet().Concentration != nil {
		t.Fatal("pending concentration cannot be dismissed")
	}
}
