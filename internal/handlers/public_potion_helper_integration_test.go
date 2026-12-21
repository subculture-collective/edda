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
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestIntegrationPublicPurchasedPotionHelper(t *testing.T) {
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
	const key = "isolated-potion-helper-native-http"
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Post("/start", startup.BuildWorld)
	r.Post("/campaigns/{id}/character/fall", h.DeclareFall)
	r.Get("/campaigns/{id}/rulings/medicine-helper", h.ListMedicineHelpers)
	r.Post("/campaigns/{id}/rulings/medicine-helper", h.DeclareMedicineHelper)
	r.Post("/campaigns/{id}/confirm", h.ConfirmAction)
	r.Get("/campaigns/{id}/rulings/potion-helper", h.ListPotionHelpers)
	r.Post("/campaigns/{id}/rulings/potion-helper", h.DeclarePotionHelper)
	r.Post("/campaigns/{id}/economy/magic-item-policy", h.OpenMagicPolicy)
	r.Post("/campaigns/{id}/economy/offers", h.OpenOffer)
	r.Post("/campaigns/{id}/rulings/backpack-volume", h.DeclareBackpackVolume)
	ch := &handlers.CharacterHandlers{Pool: testPool, Queries: q, Logger: log.Default()}
	r.Get("/campaigns/{id}/character/action-preview", ch.PreviewAction)
	owner, err := auth.GenerateToken(testUserID, key, time.Hour)
	must(err)
	send := func(method, path, raw, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	call := func(method, path, raw, token string, want int) *httptest.ResponseRecorder {
		t.Helper()
		rec := send(method, path, raw, token)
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
	must(json.Unmarshal(call("POST", "/start", `{"name":"Public Potion","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Mira","concept":"Human Cleric","background":"Acolyte"},"rules_version":"srd-5.2.1","rules_mode":"crunch"}`, owner, 200).Body.Bytes(), &created))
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
	author := prefix + "/rulings/potion-helper"
	list := author + "?actor_id=" + actor.String()
	call("GET", list, "", "", 401)
	call("GET", list, "", owner, 404)
	var fall game.DeclaredFall
	requestFall := map[string]any{"actor_id": actor, "height_feet": 20, "landing": "solid", "flying": false, "onto_creature": false, "fall_prevention": false}
	must(json.Unmarshal(call("POST", prefix+"/character/fall", encodeJSON(t, requestFall), owner, 200).Body.Bytes(), &fall))
	preview := func(kind, entry string, extra ...string) *game.ActionPreview {
		t.Helper()
		var p game.ActionPreview
		raw := call("GET", prefix+"/character/action-preview?actor_id="+actor.String()+"&"+coinQuery(kind, entry, extra...), "", owner, 200)
		must(json.Unmarshal(raw.Body.Bytes(), &p))
		return &p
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
	// Signed native purchase uses the ordinary startup coin holding; no item is seeded.
	var offer game.EconomyRecord
	call("POST", prefix+"/economy/magic-item-policy", "{}", owner, 200)
	must(json.Unmarshal(call("POST", prefix+"/economy/offers", encodeJSON(t, game.OfferFacts{LocationID: location, Direction: srd521.OfferSells, Identity: srd521.HealingPotionIdentity, PriceCP: 5000}), owner, 200).Body.Bytes(), &offer))
	buy, _ := confirm(preview(srd521.TradeBuy, offer.ID.String(), "paid", "50gp"), uuid.Nil)
	var potion, forgery uuid.UUID
	var itemProps string
	must(testPool.QueryRow(ctx, `SELECT id,properties::text FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties->>'srd521_item'=$3 AND quantity=1`, campaign, actor, srd521.HealingPotionIdentity).Scan(&potion, &itemProps))
	if !strings.Contains(itemProps, buy.ActionID.String()) || strings.Contains(itemProps, "srd521_id") {
		t.Fatalf("wrong purchase: %s", itemProps)
	}
	// Buy a different basic bottle and Backpack via the same signed trade
	// source, sign the measured volume, and use native pack confirmation.
	var secondOffer, backpackOffer game.EconomyRecord
	must(json.Unmarshal(call("POST", prefix+"/economy/offers", encodeJSON(t, game.OfferFacts{LocationID: location, Direction: srd521.OfferSells, Identity: srd521.HealingPotionIdentity, PriceCP: 5000}), owner, 200).Body.Bytes(), &secondOffer))
	secondBuy, _ := confirm(preview(srd521.TradeBuy, secondOffer.ID.String(), "paid", "50gp"), uuid.Nil)
	must(json.Unmarshal(call("POST", prefix+"/economy/offers", encodeJSON(t, game.OfferFacts{LocationID: location, Direction: srd521.OfferSells, Identity: srd521.BackpackIdentity}), owner, 200).Body.Bytes(), &backpackOffer))
	backpackBuy, _ := confirm(preview(srd521.TradeBuy, backpackOffer.ID.String(), "paid", "2gp"), uuid.Nil)
	var packed, bag uuid.UUID
	must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties#>>'{srd521_acquisition,receipt}'=$3`, campaign, actor, secondBuy.ActionID.String()).Scan(&packed))
	must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties#>>'{srd521_acquisition,receipt}'=$3`, campaign, actor, backpackBuy.ActionID.String()).Scan(&bag))
	call("POST", prefix+"/rulings/backpack-volume", encodeJSON(t, map[string]any{"actor_id": actor, "item_id": packed, "unit_volume_milli_cuft": 25}), owner, 204)
	confirm(preview(srd521.BackpackStore, bag.String(), "items", packed.String()), uuid.Nil)
	// Test-only counterfeit sharing the same acquisition certificate is not a second bought potion.
	must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Copied Bottle','consumable','common',1,$3::jsonb) RETURNING id`, campaign, actor, itemProps).Scan(&forgery))
	confirm(preview(srd521.FallResolve, fall.ID), uuid.Nil, 5, 5)
	aid := func() *game.ActionPreview { return preview(srd521.AllyAid, potion.String()) }
	if aid().Available || preview(srd521.AllyAid, forgery.String()).Available || preview(srd521.ConsumableUse, potion.String()).Available {
		t.Fatal("recognized owner action absent its Potion helper or generic route widened")
	}
	// Neither a known living helper nor signed Medicine authorization is a Potion authorization.
	var medicine game.MedicineHelperScene
	medPath := prefix + "/rulings/medicine-helper"
	must(json.Unmarshal(call("GET", medPath+"?actor_id="+actor.String(), "", owner, 200).Body.Bytes(), &medicine))
	if len(medicine.Helpers) != 1 || medicine.Helpers[0].ID != helper {
		t.Fatal(medicine.Helpers)
	}
	yes, no := true, false
	feet, far := 5, 6
	call("POST", medPath, encodeJSON(t, game.MedicineHelperDeclaration{ActorID: actor, NPCID: helper, LocationID: location, Revision: medicine.Helpers[0].Revision, Distance: &feet, Sight: &yes, Cover: "none", Conscious: &yes, Willing: &yes}), owner, 200)
	if aid().Available || !preview(srd521.AllyAid, srd521.AllyAidMedicine).Available {
		t.Fatal("Medicine authorization crossed scopes")
	}
	get := func() game.PotionHelperPotion {
		t.Helper()
		response := call("GET", list, "", owner, 200)
		if response.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("private potion list cacheable")
		}
		var s game.PotionHelperScene
		must(json.Unmarshal(response.Body.Bytes(), &s))
		if s.ActorID != actor || s.LocationID != location || len(s.Potions) != 1 || s.Potions[0].ID != potion || len(s.Helpers) != 1 || s.Helpers[0].ID != helper {
			t.Fatalf("wrong controls: %s", response.Body.String())
		}
		for _, x := range []string{buy.ActionID.String(), forgery.String(), packed.String(), hidden.String(), unknown.String(), horse.String(), "price_cp", "acquisition", "token"} {
			if strings.Contains(response.Body.String(), x) {
				t.Fatalf("private list exposed %s", x)
			}
		}
		return s.Potions[0]
	}
	d := game.PotionHelperDeclaration{ActorID: actor, NPCID: helper, LocationID: location, ItemID: potion, Revision: get().Revision, Distance: &feet, Willing: &yes, Conscious: &yes, ClearPath: &yes, AbleToAdminister: &yes}
	var stranger uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO users(name) VALUES('Foreign Potion reader') RETURNING id`).Scan(&stranger))
	t.Cleanup(func() { _, _ = testPool.Exec(context.Background(), `DELETE FROM users WHERE id=$1`, stranger) })
	foreign, err := auth.GenerateToken(stranger, key, time.Hour)
	must(err)
	call("GET", list, "", foreign, 404)
	call("POST", author, encodeJSON(t, d), foreign, 404)
	bad := d
	bad.ItemID = forgery
	call("POST", author, encodeJSON(t, bad), owner, 404)
	bad.ItemID = packed
	call("POST", author, encodeJSON(t, bad), owner, 404)
	if preview(srd521.AllyAid, packed.String()).Available {
		t.Fatal("physically packed genuine purchase offered for administration")
	}

	for _, id := range []uuid.UUID{hidden, unknown, horse, uuid.New()} {
		bad = d
		bad.NPCID = id
		call("POST", author, encodeJSON(t, bad), owner, 404)
	}
	bad = d
	bad.Distance = &far
	call("POST", author, encodeJSON(t, bad), owner, 422)
	bad = d
	bad.AbleToAdminister = &no
	call("POST", author, encodeJSON(t, bad), owner, 422)
	bad = d
	bad.ClearPath = &no
	call("POST", author, encodeJSON(t, bad), owner, 422)
	var savedStats []byte
	must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, actor).Scan(&savedStats))
	_, err = testPool.Exec(ctx, `UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, actor)
	must(err)
	call("GET", list, "", owner, 404)
	call("POST", author, encodeJSON(t, d), owner, 404)
	_, err = testPool.Exec(ctx, `UPDATE player_characters SET stats=$2::jsonb WHERE id=$1`, actor, savedStats)
	must(err)
	_, err = testPool.Exec(ctx, `UPDATE npcs SET updated_at=clock_timestamp() WHERE id=$1`, helper)
	must(err)
	call("POST", author, encodeJSON(t, d), owner, 409)
	d.Revision = get().Revision
	var grant struct {
		Token uuid.UUID `json:"token"`
	}
	must(json.Unmarshal(call("POST", author, encodeJSON(t, d), owner, 200).Body.Bytes(), &grant))
	if grant.Token == uuid.Nil {
		t.Fatal("missing certificate")
	}
	before := campaignSnapshot(t, campaign)
	p := aid()
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != helper || len(p.Costs) != 1 || p.Costs[0].ResourceID != "item:"+potion.String() {
		t.Fatalf("potion preview %+v", p)
	}
	if campaignSnapshot(t, campaign) != before {
		t.Fatal("inert preview wrote")
	}
	snap := func() (hp, stock, cert int) {
		t.Helper()
		must(testPool.QueryRow(ctx, `SELECT p.hp,i.quantity,(SELECT count(*) FROM srd521_potion_helper_rulings WHERE token=$3) FROM player_characters p,items i WHERE p.id=$1 AND i.id=$2`, actor, potion, grant.Token).Scan(&hp, &stock, &cert))
		return
	}
	if hp, n, k := snap(); hp != 0 || n != 1 || k != 1 {
		t.Fatalf("before: %d %d %d", hp, n, k)
	}
	wrong := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: hidden}
	call("POST", prefix+"/confirm", encodeJSON(t, wrong), owner, 409)
	attempt := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: helper}
	dice.calls, dice.faces = 0, []int{2, 3}
	restore := rejectWrite(t, "session_logs", "INSERT")
	_, err = e.ConfirmAction(ctx, campaign, attempt)
	restore()
	if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, campaign) != before {
		t.Fatalf("rollback: %v", err)
	}
	if hp, n, k := snap(); hp != 0 || n != 1 || k != 1 {
		t.Fatalf("after rollback: %d %d %d", hp, n, k)
	}
	dice.calls, dice.faces = 0, []int{2, 3}
	// Two independently signed requests compete for the same dose and grant.
	rival := attempt
	rival.ActionID = uuid.New()
	body := encodeJSON(t, rival)
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- send("POST", prefix+"/confirm", body, owner) }()
	first := send("POST", prefix+"/confirm", encodeJSON(t, attempt), owner)
	second := <-done
	if second.Code == 200 {
		first, second = second, first
		attempt = rival
	}
	if first.Code != 200 || second.Code != 409 {
		t.Fatalf("competing confirmations returned %d and %d", first.Code, second.Code)
	}
	state, err := e.GetActionReceipt(ctx, campaign, attempt.ActionID)
	must(err)
	outcome := receiptAs[srd521.ZeroHPReceipt](t, state.Result)
	if outcome.Healing == nil || outcome.Healing.QuantityBefore != 1 || outcome.Healing.QuantityAfter != 0 || outcome.HPAfter != 7 || outcome.DeathSave != nil || outcome.Condition == nil || outcome.Condition.After.Unconscious || !outcome.Condition.After.Prone || outcome.TimeAfter-outcome.TimeBefore != 6 {
		t.Fatalf("native potion receipt %+v", outcome)
	}
	if hp, n, k := snap(); hp != 7 || n != 0 || k != 0 {
		t.Fatalf("after confirm: %d %d %d", hp, n, k)
	}
	again := call("POST", prefix+"/confirm", encodeJSON(t, attempt), owner, 200)
	if dice.calls != 2 || !jsonEqual(t, json.RawMessage(first.Body.Bytes()), json.RawMessage(again.Body.Bytes())) {
		t.Fatal("retry re-rolled/consumed")
	}
	var history string
	must(testPool.QueryRow(ctx, `SELECT llm_response||COALESCE(tool_calls::text,'') FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, campaign).Scan(&history))
	for _, secret := range []string{actor.String(), grant.Token.String(), buy.ActionID.String(), potion.String(), helper.String(), d.Revision, "price_cp", "srd521_acquisition"} {
		if strings.Contains(first.Body.String(), secret) || strings.Contains(history, secret) {
			t.Fatalf("private identifier exposed: %s", secret)
		}
	}
}
