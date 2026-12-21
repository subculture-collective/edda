//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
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

func TestIntegrationPublicPurchasedGreaterPotion(t *testing.T) {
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
	const key = "isolated-greater-potion-native-http"
	r.Use(auth.NewJWTMiddleware(key, q, nil).Authenticate)
	r.Post("/start", startup.BuildWorld)
	r.Post("/campaigns/{id}/character/fall", h.DeclareFall)
	r.Post("/campaigns/{id}/confirm", h.ConfirmAction)
	r.Post("/campaigns/{id}/economy/magic-item-policy", h.OpenMagicPolicy)
	r.Post("/campaigns/{id}/economy/offers", h.OpenOffer)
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
	must(json.Unmarshal(call("POST", "/start", `{"name":"Public Greater Potion","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Mira","concept":"Human Cleric","background":"Acolyte"},"rules_version":"srd-5.2.1","rules_mode":"crunch"}`, owner, 200).Body.Bytes(), &created))
	campaign := created.Campaign.ID
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, campaign) })
	pcs, err := q.GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(campaign))
	must(err)
	if len(pcs) != 1 || pcs[0].Level != 1 || !pcs[0].CurrentLocationID.Valid {
		t.Fatalf("ordinary startup: %+v", pcs)
	}
	actor, location := dbutil.FromPgtype(pcs[0].ID), dbutil.FromPgtype(pcs[0].CurrentLocationID)
	prefix := "/campaigns/" + campaign.String()
	preview := func(kind, entry string, extra ...string) *game.ActionPreview {
		t.Helper()
		var p game.ActionPreview
		rec := call("GET", prefix+"/character/action-preview?actor_id="+actor.String()+"&"+coinQuery(kind, entry, extra...), "", owner, 200)
		must(json.Unmarshal(rec.Body.Bytes(), &p))
		return &p
	}
	request := func(p *game.ActionPreview, target uuid.UUID) engine.PreparedAction {
		t.Helper()
		if !p.Available {
			t.Fatalf("unavailable: %+v", p)
		}
		return engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: target}
	}
	confirm := func(req engine.PreparedAction, faces ...int) *httptest.ResponseRecorder {
		t.Helper()
		dice.calls, dice.faces = 0, faces
		rec := call("POST", prefix+"/confirm", encodeJSON(t, req), owner, 200)
		if dice.calls != len(faces) {
			t.Fatalf("rolled %d times, expected %v", dice.calls, faces)
		}
		return rec
	}
	call("POST", prefix+"/economy/magic-item-policy", "{}", owner, 200)
	buy := func(identity string) uuid.UUID {
		t.Helper()
		var offer game.EconomyRecord
		must(json.Unmarshal(call("POST", prefix+"/economy/offers", encodeJSON(t, game.OfferFacts{LocationID: location, Direction: srd521.OfferSells, Identity: identity, PriceCP: 100}), owner, 200).Body.Bytes(), &offer))
		req := request(preview(srd521.TradeBuy, offer.ID.String(), "paid", "1gp"), uuid.Nil)
		confirm(req)
		var item uuid.UUID
		must(testPool.QueryRow(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2
    AND properties->>'srd521_item'=$3 AND properties->'srd521_acquisition'->>'receipt'=$4 AND quantity=1`, campaign, actor, identity, req.ActionID.String()).Scan(&item))
		return item
	}
	item := buy(srd521.GreaterPotionIdentity)
	basic := buy(srd521.HealingPotionIdentity)
	entry := item.String() + game.DrinkGreaterPotionSuffix
	stock := func(id uuid.UUID) (hp, max, n int) {
		t.Helper()
		must(testPool.QueryRow(ctx, `SELECT p.hp,p.max_hp,i.quantity FROM player_characters p,items i WHERE p.id=$1 AND i.id=$2`, actor, id).Scan(&hp, &max, &n))
		return
	}
	if p := preview(srd521.ItemUse, entry); p.Available || !strings.Contains(p.Reason, "maximum Hit Points") {
		t.Fatalf("full-HP consumed or untruthful: %+v", p)
	}
	if _, _, n := stock(item); n != 1 {
		t.Fatal("full HP changed stock")
	}
	fall := func(face int) {
		t.Helper()
		var f game.DeclaredFall
		raw := map[string]any{"actor_id": actor, "height_feet": 10, "landing": "solid", "flying": false, "onto_creature": false, "fall_prevention": false}
		must(json.Unmarshal(call("POST", prefix+"/character/fall", encodeJSON(t, raw), owner, 200).Body.Bytes(), &f))
		confirm(request(preview(srd521.FallResolve, f.ID), uuid.Nil), face)
	}
	fall(5)
	for _, pair := range [][2]string{{srd521.ItemUse, basic.String() + game.DrinkGreaterPotionSuffix}, {srd521.ConsumableUse, item.String()}, {srd521.AllyAid, item.String()}, {srd521.ItemUse, uuid.NewString() + game.DrinkGreaterPotionSuffix}} {
		if p := preview(pair[0], pair[1]); p.Available {
			t.Fatalf("wrong tier or action available: %+v", p)
		}
	}
	var forged uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO items (campaign_id,player_character_id,name,item_type,rarity,quantity,properties)
 SELECT campaign_id,player_character_id,'Copied purchase',item_type,rarity,1,properties FROM items WHERE id=$1 RETURNING id`, item).Scan(&forged))
	if p := preview(srd521.ItemUse, forged.String()+game.DrinkGreaterPotionSuffix); p.Available {
		t.Fatalf("copied purchase became usable: %+v", p)
	}
	hp, max, n := stock(item)
	if hp != max-5 || hp <= 0 || n != 1 {
		t.Fatalf("precondition: %d/%d, stock %d", hp, max, n)
	}
	p := preview(srd521.ItemUse, entry)
	req := request(p, uuid.Nil)
	wrong := request(p, uuid.New())
	call("POST", prefix+"/confirm", encodeJSON(t, wrong), owner, 409)
	before := campaignSnapshot(t, campaign)
	dice.calls, dice.faces = 0, []int{1, 2, 3, 4}
	restore := rejectWrite(t, "session_logs", "INSERT")
	_, err = e.ConfirmAction(ctx, campaign, req)
	restore()
	if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, campaign) != before {
		t.Fatalf("atomic rollback: %v", err)
	}
	if after, _, units := stock(item); after != hp || units != 1 {
		t.Fatalf("rollback hp/stock %d %d", after, units)
	}
	result := confirm(req, 1, 2, 3, 4)
	state, err := e.GetActionReceipt(ctx, campaign, req.ActionID)
	must(err)
	receipt := receiptAs[srd521.ItemReceipt](t, state.Result)
	if receipt.GreaterPotion == nil || *receipt.GreaterPotion != (srd521.GreaterPotionReceipt{Dice: [4]int{1, 2, 3, 4}, Bonus: 4, Rolled: 14, Healing: 5, Before: hp, After: max}) || receipt.Action != "bonus" {
		t.Fatalf("wrong exact receipt: %+v", receipt)
	}
	if len(receipt.SourceIDs) != 1 || receipt.SourceIDs[0] != srd521.GreaterPotionIdentity || !strings.Contains(result.Body.String(), "One potion consumed") {
		t.Fatalf("source/receipt: %s", result.Body)
	}
	var history string
	must(testPool.QueryRow(ctx, `SELECT llm_response||COALESCE(tool_calls::text,'') FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, campaign).Scan(&history))
	for _, secret := range []string{item.String(), "srd521_acquisition", "price_cp", p.ExpectedRevision} {
		if strings.Contains(history, secret) || strings.Contains(result.Body.String(), secret) {
			t.Fatalf("private purchase or item leaked: %q", secret)
		}
	}
	if after, _, units := stock(item); after != max || units != 0 {
		t.Fatalf("confirmation hp/stock %d %d", after, units)
	}
	if again := confirm(req); !jsonEqual(t, json.RawMessage(result.Body.Bytes()), json.RawMessage(again.Body.Bytes())) {
		t.Fatalf("same-ID recovery: %s vs %s", again.Body, result.Body)
	}
	if _, _, count := stock(basic); count != 1 {
		t.Fatal("basic stock changed")
	}

	// Separately seed only the canonical hostile-fixture positioning fact for
	// the live encounter gate; all actor, potion, purchase and actions are native.
	second := buy(srd521.GreaterPotionIdentity)
	fall(3)
	blockedEntry := second.String() + game.DrinkGreaterPotionSuffix
	stale := request(preview(srd521.ItemUse, blockedEntry), uuid.Nil)
	var foe uuid.UUID
	space := fmt.Sprintf(`{"srd521_target":{"profile":"ordinary-spatial-fixture-v1","actor_id":"%s","distance_feet":30,"line_of_sight":true,"cover":"none"}}`, actor)
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,location_id,name,hp,properties) VALUES($1,$2,'Practice foe',7,$3) RETURNING id`, campaign, location, space).Scan(&foe))
	must(game.NewNPCService(q).LogNPCDialogue(ctx, domain.NPCDialogueLogEntry{CampaignID: campaign, LocationID: location, NPCID: foe, FormattedDialogue: "Practice foe: Stand back."}))
	confirm(request(preview(combat.EncounterStart, ""), foe), 20, 1)
	enc, err := game.ReadEncounter(ctx, testPool, campaign)
	must(err)
	if enc == nil || enc.Status != "active" || enc.Active().ID != actor {
		t.Fatalf("no real active encounter: %+v", enc)
	}
	if p := preview(srd521.ItemUse, blockedEntry); p.Available || !strings.Contains(p.Reason, "outside encounters") {
		t.Fatalf("live refusal: %+v", p)
	}
	call("POST", prefix+"/confirm", encodeJSON(t, stale), owner, 409)
	if after, _, units := stock(second); after != max-3 || units != 1 {
		t.Fatalf("live refusal wrote: %d %d", after, units)
	}
}
