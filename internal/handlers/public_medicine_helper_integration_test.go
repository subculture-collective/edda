//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type medicineStartupProvider struct{ creationProvider }

func (p *medicineStartupProvider) Complete(ctx context.Context, m []llm.Message, tools []llm.Tool) (*llm.Response, error) {
	response, err := p.creationProvider.Complete(ctx, m, tools)
	if err == nil && p.calls == 1 {
		response.Content = strings.ReplaceAll(response.Content, "Guard", "Priest Acolyte")
	}
	return response, err
}

func TestIntegrationPublicMedicineHelper(t *testing.T) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := statedb.New(testPool)
	dice := &fallFaces{}
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
	must(err)
	h := &handlers.ActionHandlers{Engine: e, Logger: log.Default()}
	startup := handlers.NewStartupHandlers(&medicineStartupProvider{creationProvider{t: t}}, q, log.Default(), testPool)
	r := chi.NewRouter()
	const key = "isolated-medicine-helper-native-http"
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Post("/start", startup.BuildWorld)
	r.Post("/campaigns/{id}/character/fall", h.DeclareFall)
	r.Get("/campaigns/{id}/rulings/medicine-helper", h.ListMedicineHelpers)
	r.Post("/campaigns/{id}/rulings/medicine-helper", h.DeclareMedicineHelper)
	r.Post("/campaigns/{id}/confirm", h.ConfirmAction)
	owner, err := auth.GenerateToken(testUserID, key, time.Hour)
	must(err)
	call := func(method, path, raw, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, rec.Code, want, rec.Body.String())
		}
		return rec
	}
	var created struct {
		Campaign struct {
			ID uuid.UUID `json:"id"`
		} `json:"campaign"`
	}
	must(json.Unmarshal(call("POST", "/start", `{"name":"Public Medicine","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Mira","concept":"Human Cleric","background":"Acolyte"},"rules_version":"srd-5.2.1","rules_mode":"crunch"}`, owner, 200).Body.Bytes(), &created))
	campaign := created.Campaign.ID
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	pcs, err := q.GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(campaign))
	must(err)
	if len(pcs) != 1 || pcs[0].Level != 1 || !pcs[0].CurrentLocationID.Valid {
		t.Fatalf("ordinary startup: %+v", pcs)
	}
	actor, location := dbutil.FromPgtype(pcs[0].ID), dbutil.FromPgtype(pcs[0].CurrentLocationID)
	var helper, hidden, unknown uuid.UUID
	must(testPool.QueryRow(ctx, `SELECT id FROM npcs WHERE campaign_id=$1 AND location_id=$2 AND name='Priest Acolyte' AND alive AND hp IS NULL`, campaign, location).Scan(&helper))
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,location_id,properties) VALUES($1,'Hidden helper',$2,'{"hidden":true}') RETURNING id`, campaign, location).Scan(&hidden))
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,location_id) VALUES($1,'Undisclosed helper',$2) RETURNING id`, campaign, location).Scan(&unknown))
	must(game.NewNPCService(q).LogNPCDialogue(ctx, domain.NPCDialogueLogEntry{CampaignID: campaign, LocationID: location, NPCID: helper, FormattedDialogue: "Priest Acolyte: Welcome."}))
	var horse uuid.UUID
	_, rev, err := srd521.FormRecord(srd521.RidingHorseForm)
	must(err)
	form, err := srd521.NewFormSnapshot(srd521.RidingHorseForm, rev, "large")
	must(err)
	facts := combat.HorseFacts{Form: form, Willing: true, Anatomy: true}
	_, err = facts.Record()
	must(err)
	props := map[string]any{"srd521_target": map[string]any{"profile": "ordinary-spatial-fixture-v1", "side": "ally", "encounter_group": "yard", "actor_id": actor, "distance_feet": 5, "line_of_sight": true, "cover": "none", "riding_horse": facts}}
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,location_id,hp,properties) VALUES($1,'Chestnut',$2,13,$3::jsonb) RETURNING id`, campaign, location, encodeJSON(t, props)).Scan(&horse))
	_, err = testPool.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,location_id,player_input,input_type,llm_response,npcs_involved)
 SELECT $1,COALESCE(MAX(turn_number),0)+1,$2,'Look around','game_action','Chestnut steps into view.',$3 FROM session_logs WHERE campaign_id=$1`, campaign, location, []uuid.UUID{horse, hidden})
	must(err)
	prefix := "/campaigns/" + campaign.String()
	author := prefix + "/rulings/medicine-helper"
	list := author + "?actor_id=" + actor.String()
	call("GET", list, "", "", 401)
	call("GET", list, "", owner, 404)
	var fall game.DeclaredFall
	requestFall := map[string]any{"actor_id": actor, "height_feet": 20, "landing": "solid", "flying": false, "onto_creature": false, "fall_prevention": false}
	must(json.Unmarshal(call("POST", prefix+"/character/fall", encodeJSON(t, requestFall), owner, 200).Body.Bytes(), &fall))
	preview := func(kind, entry string) *game.ActionPreview {
		t.Helper()
		c, pc, err := game.ReadActionSnapshot(ctx, testPool, campaign, actor, testUserID, false)
		must(err)
		prepared, err := game.PrepareStoredAction(ctx, testPool, c, pc, game.ActionIntent{ActorID: actor, Kind: kind, EntryID: entry}, false)
		must(err)
		return prepared.Preview
	}
	confirm := func(p *game.ActionPreview, target uuid.UUID, faces ...int) (engine.PreparedAction, *httptest.ResponseRecorder) {
		t.Helper()
		if !p.Available {
			t.Fatalf("unavailable action: %+v", p)
		}
		dice.calls, dice.faces = 0, faces
		req := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: target}
		rec := call("POST", prefix+"/confirm", encodeJSON(t, req), owner, 200)
		if dice.calls != len(faces) {
			t.Fatalf("unexpected dice: %d for %v", dice.calls, faces)
		}
		return req, rec
	}
	confirm(preview(srd521.FallResolve, fall.ID), uuid.Nil, 5, 5)
	med := func() *game.ActionPreview { return preview(srd521.AllyAid, srd521.AllyAidMedicine) }
	if p := med(); p.Available || len(p.Targets) != 0 {
		t.Fatalf("unruled aid available: %+v", p)
	}
	get := func() game.MedicineHelperChoice {
		res := call("GET", list, "", owner, 200)
		if res.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("private list cacheable")
		}
		var s game.MedicineHelperScene
		must(json.Unmarshal(res.Body.Bytes(), &s))
		if s.LocationID != location || len(s.Helpers) != 1 || s.Helpers[0].ID != helper || strings.Contains(res.Body.String(), "Hidden") ||
			strings.Contains(res.Body.String(), "Undisclosed") {
			t.Fatalf("bad helper visibility: %s", res.Body.String())
		}
		return s.Helpers[0]
	}
	yes, no := true, false
	feet, far := 5, 6
	d := game.MedicineHelperDeclaration{ActorID: actor, NPCID: helper, LocationID: location, Revision: get().Revision, Distance: &feet, Sight: &yes, Cover: "none", Conscious: &yes, Willing: &yes}
	var stranger uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO users(name) VALUES('Foreign Medicine reader') RETURNING id`).Scan(&stranger))
	t.Cleanup(func() { _, _ = testPool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, stranger) })
	foreign, err := auth.GenerateToken(stranger, key, time.Hour)
	must(err)
	other := newResourceTable(t, "fighter", 1, 16)
	var who uuid.UUID
	must(testPool.QueryRow(ctx, `SELECT user_id FROM player_characters WHERE id=$1`, other.actor).Scan(&who))
	if who != testUserID {
		t.Fatal("wrong actor control needs same owner")
	}
	wrong := d
	wrong.ActorID = other.actor
	for _, denied := range []*httptest.ResponseRecorder{call("GET", list, "", foreign, 404), call("POST", author, encodeJSON(t, d), foreign, 404), call("GET", author+"?actor_id="+other.actor.String(), "", owner, 404), call("POST", author, encodeJSON(t, wrong), owner, 404)} {
		for _, field := range []string{helper.String(), d.Revision, "Priest Acolyte", actor.String()} {
			if strings.Contains(denied.Body.String(), field) {
				t.Fatal("foreign disclosure")
			}
		}
	}
	invalid := d
	invalid.NPCID = horse
	call("POST", author, encodeJSON(t, invalid), owner, 404)
	invalid.NPCID = hidden
	call("POST", author, encodeJSON(t, invalid), owner, 404)
	invalid.NPCID = unknown
	call("POST", author, encodeJSON(t, invalid), owner, 404)
	invalid.NPCID = uuid.New()
	call("POST", author, encodeJSON(t, invalid), owner, 404)
	invalid = d
	invalid.ActorID = uuid.New()
	call("POST", author, encodeJSON(t, invalid), owner, 404)
	invalid = d
	invalid.Distance = &far
	call("POST", author, encodeJSON(t, invalid), owner, 422)
	invalid = d
	invalid.Conscious = &no
	call("POST", author, encodeJSON(t, invalid), owner, 422)
	invalid = d
	invalid.Willing = &no
	call("POST", author, encodeJSON(t, invalid), owner, 422)
	invalid = d
	invalid.Sight = &no
	call("POST", author, encodeJSON(t, invalid), owner, 422)
	invalid = d
	invalid.Cover = "total"
	call("POST", author, encodeJSON(t, invalid), owner, 422)
	_, err = testPool.Exec(ctx, `UPDATE npcs SET updated_at=clock_timestamp() WHERE id=$1`, helper)
	must(err)
	call("POST", author, encodeJSON(t, d), owner, 409)
	d.Revision = get().Revision
	certify := func() uuid.UUID {
		var grant struct {
			Token uuid.UUID `json:"token"`
		}
		must(json.Unmarshal(call("POST", author, encodeJSON(t, d), owner, 200).Body.Bytes(), &grant))
		if grant.Token == uuid.Nil {
			t.Fatal("empty private grant")
		}
		return grant.Token
	}
	cert := certify()
	if again := certify(); again != cert {
		t.Fatal("certification retry changed token")
	}
	// Stock the existing item formats only to isolate the helper authorization check.
	var kit, bottle uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Kit','misc','common',1,jsonb_build_object('srd521_item',$3::text)) RETURNING id`, campaign, actor, srd521.HealersKitSource).Scan(&kit))
	must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Potion of Healing','consumable','common',1,'{"srd521_id":"potion-of-healing"}') RETURNING id`, campaign, actor).Scan(&bottle))
	stocked := campaignSnapshot(t, campaign)
	for _, entry := range []string{kit.String() + game.HealersKitSuffix, bottle.String()} {
		blocked := preview(srd521.AllyAid, entry)
		if blocked.Available || len(blocked.Targets) != 0 || !strings.Contains(blocked.Reason, "No ally here") {
			t.Fatalf("stocked negative: %+v", blocked)
		}
		forged := engine.PreparedAction{ActionID: uuid.New(), Intent: blocked.Intent, ExpectedRevision: med().ExpectedRevision, TargetID: helper}
		call("POST", prefix+"/confirm", encodeJSON(t, forged), owner, 409)
	}
	if campaignSnapshot(t, campaign) != stocked {
		t.Fatal("stocked refusal changed state")
	}
	_, err = testPool.Exec(ctx, `DELETE FROM items WHERE id IN ($1,$2)`, kit, bottle)
	must(err)
	snapshot := campaignSnapshot(t, campaign)
	p := med()
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != helper || !strings.Contains(p.Targets[0].Label, "+4") || len(p.Costs) != 0 || campaignSnapshot(t, campaign) != snapshot {
		t.Fatalf("preview was not inert and free: %+v", p)
	}
	fake := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: hidden}
	call("POST", prefix+"/confirm", encodeJSON(t, fake), owner, 409)
	if snapshot != campaignSnapshot(t, campaign) {
		t.Fatal("hidden confirmation mutated the scene")
	}
	queued := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: helper}
	restore := rejectWrite(t, "session_logs", "INSERT")
	dice.calls, dice.faces = 0, []int{6}
	_, err = e.ConfirmAction(ctx, campaign, queued)
	restore()
	if err == nil || !strings.Contains(err.Error(), "injected stage failure") || snapshot != campaignSnapshot(t, campaign) {
		t.Fatalf("aid rollback: %v", err)
	}
	fail, failReply := confirm(med(), helper, 5, 9)
	saved, err := e.GetActionReceipt(ctx, campaign, fail.ActionID)
	must(err)
	outcome := receiptAs[srd521.ZeroHPReceipt](t, saved.Result)
	if outcome.Total != 9 || outcome.After.Stable || outcome.DeathSave == nil || outcome.DeathSave.Die != 9 ||
		outcome.HPAfter != 0 || outcome.TimeAfter-outcome.TimeBefore != 6 {
		t.Fatalf("real failed Medicine and Death Save: %+v", outcome)
	}
	old := call("POST", prefix+"/confirm", encodeJSON(t, fail), owner, 200)
	if !jsonEqual(t, json.RawMessage(old.Body.Bytes()), json.RawMessage(failReply.Body.Bytes())) || dice.calls != 2 {
		t.Fatal("retry re-ran the action")
	}
	if p := med(); p.Available || len(p.Targets) != 0 {
		t.Fatalf("old grant survived patient revision: %+v", p)
	}
	d.Revision = get().Revision
	_ = certify()
	success, response := confirm(med(), helper, 6)
	saved, err = e.GetActionReceipt(ctx, campaign, success.ActionID)
	must(err)
	outcome = receiptAs[srd521.ZeroHPReceipt](t, saved.Result)
	if outcome.Total != 10 || !outcome.After.Stable || outcome.HPAfter != 0 || outcome.DeathSave != nil || outcome.TimeAfter-outcome.TimeBefore != 6 {
		t.Fatalf("real stable at 0HP: %+v", outcome)
	}
	var hp, slots int
	var unconscious, potion bool
	var raw string
	must(testPool.QueryRow(ctx, `SELECT hp,(stats#>>'{srd521,casting,slots}')::int,COALESCE(stats#>'{srd521_conditions,unconscious}'='true'::jsonb,false),
 EXISTS(SELECT 1 FROM items WHERE player_character_id=$1 AND item_type='consumable')
 FROM player_characters WHERE id=$1`, actor).Scan(&hp, &slots, &unconscious, &potion))
	must(testPool.QueryRow(ctx, `SELECT COALESCE(tool_calls::text,'') FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, campaign).Scan(&raw))
	if hp != 0 || slots != 2 || !unconscious || potion {
		t.Fatalf("unexpected state: hp=%d slots=%d unconscious=%t potion=%t", hp, slots, unconscious, potion)
	}
	for _, v := range []string{cert.String(), d.Revision, hidden.String(), unknown.String(), "distance_feet", "line_of_sight"} {
		if strings.Contains(raw, v) || strings.Contains(response.Body.String(), v) {
			t.Fatalf("certificate details leaked: %s", v)
		}
	}
}
