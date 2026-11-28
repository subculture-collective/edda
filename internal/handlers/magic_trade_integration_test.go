//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// TestIntegrationMagicItemTrade covers #2085.
func TestIntegrationMagicItemTrade(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":7000}`)
	armor := itemVariant("armor-1-2-or-3", "plus-1")
	plate := itemVariant("plate-armor", "standard")
	potion := itemVariant("potion-of-healing", "basic")
	offerBody := func(direction, identity, extra string) string {
		return fmt.Sprintf(`{"location_id":%q,"direction":%q,"identity":%q%s}`, f.market, direction, identity, extra)
	}
	priced := `,"price_cp":600000,"base":"` + plate + `"`

	// Off by default: no magic offer exists, so nothing can be traded.
	f.refuseRule(f.router, "offers", offerBody("sells", armor, priced), http.StatusConflict, "policy on")
	f.refuseRule(f.stranger, "magic-item-policy", `{}`, http.StatusNotFound, "campaign not found")
	f.refuseRule(f.router, "magic-item-policy", `{"price_cp":1}`, http.StatusUnprocessableEntity, "")
	policy := f.rule("magic-item-policy", `{}`)
	f.refuseRule(f.router, "magic-item-policy", `{}`, http.StatusConflict, "already open")

	// No GM price, no offer. Nothing else carries a price.
	for _, extra := range []string{`,"base":"` + plate + `"`, `,"price_cp":0,"base":"` + plate + `"`, `,"price_cp":-1,"base":"` + plate + `"`} {
		f.refuseRule(f.router, "offers", offerBody("sells", armor, extra), http.StatusUnprocessableEntity, "price_cp")
	}
	f.refuseRule(f.router, "offers", offerBody("sells", armor, `,"price_cp":600000`), http.StatusUnprocessableEntity, "base")
	f.refuseRule(f.router, "offers", offerBody("sells", armor, `,"price_cp":600000,"base":"`+itemVariant("longsword", "standard")+`"`), http.StatusUnprocessableEntity, "cannot be made from")
	f.refuseRule(f.router, "offers", offerBody("sells", itemVariant("adamantine-armor", "standard"), `,"price_cp":1,"base":"`+itemVariant("hide-armor", "standard")+`"`), http.StatusUnprocessableEntity, "cannot be made from")
	f.refuseRule(f.router, "offers", offerBody("sells", potion, `,"price_cp":4000,"base":"`+plate+`"`), http.StatusUnprocessableEntity, "incorporates no Equipment")
	for _, extra := range []string{`,"price_cp":1500`, `,"base":"` + plate + `"`} {
		f.refuseRule(f.router, "offers", offerBody("sells", itemVariant("longsword", "standard"), extra), http.StatusUnprocessableEntity, "Only a magic-item offer")
	}

	// The guide is the GM's, derived and never applied.
	guide := func(identity, base string) (int, srd521.MagicValueGuide) {
		t.Helper()
		before := f.snapshot()
		recorder := f.call(f.router, http.MethodGet, "/economy/magic-item-guide?"+url.Values{"identity": {identity}, "base": {base}}.Encode(), "")
		var g srd521.MagicValueGuide
		if recorder.Code == http.StatusOK {
			f.must(json.Unmarshal(recorder.Body.Bytes(), &g))
		}
		if f.snapshot() != before {
			t.Fatal("the guide wrote")
		}
		return recorder.Code, g
	}
	if code, g := guide(armor, plate); code != http.StatusOK || g.ValueCP != 550000 || g.Rarity != "rare" || g.Availability != srd521.MagicAvailabilityText {
		t.Fatalf("armor guide: %d %+v", code, g)
	}
	if code, g := guide(potion, ""); code != http.StatusOK || g.ValueCP != 5000 {
		t.Fatalf("potion guide: %d %+v", code, g)
	}
	if code, g := guide(itemVariant("dragon-orb", "standard"), ""); code != http.StatusOK || g.ValueCP != 0 || g.Value != "priceless" {
		t.Fatalf("artifact guide: %d %+v", code, g)
	}
	if code, g := guide(itemVariant("spell-scroll", "level-1"), ""); code != http.StatusOK || g.ValueCP != 0 || !strings.Contains(g.Value, "No guide value") {
		t.Fatalf("scroll guide: %d %+v", code, g)
	}
	stranger := f.call(f.stranger, http.MethodGet, "/economy/magic-item-guide?identity="+url.QueryEscape(potion), "")
	if stranger.Code != http.StatusNotFound {
		t.Fatalf("stranger guide: %d %s", stranger.Code, stranger.Body)
	}

	recorder := f.call(f.router, http.MethodPost, "/economy/offers", offerBody("sells", armor, priced))
	var offer game.EconomyRecord
	f.must(json.Unmarshal(recorder.Body.Bytes(), &offer))
	if recorder.Code != http.StatusOK || offer.Guide == nil || offer.Guide.ValueCP != 550000 {
		t.Fatalf("offer with guide: %d %s", recorder.Code, recorder.Body)
	}
	buy := func(record uuid.UUID, coins ...string) string {
		return coinQuery(srd521.TradeBuy, record.String(), coins...)
	}
	// The guide value is not the price.
	f.unavailable(buy(offer.ID, "paid", "5500gp"), "must equal the price of 6000 GP")
	for _, forged := range []string{"price_cp=1", "policy=on"} {
		recorder := f.call(f.router, http.MethodGet, "/character/action-preview?actor_id="+f.actor.String()+"&"+buy(offer.ID)+"&"+forged, "")
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", forged, recorder.Code, recorder.Body)
		}
	}
	// The player sees the GM's price, never the guide or availability text.
	sheet := f.sheet()
	if len(sheet.Economy.Offers) != 1 || sheet.Economy.Offers[0].Name != "Armor, +1 (Plate Armor)" || sheet.Economy.Offers[0].PriceCP != 600000 {
		t.Fatalf("sheet offer: %+v", sheet.Economy.Offers)
	}
	p := f.ready(buy(offer.ID, "paid", "6000gp"))
	encodedSheet, err := json.Marshal(sheet)
	f.must(err)
	encodedPreview, err := json.Marshal(p)
	f.must(err)
	for _, shown := range []string{string(encodedSheet), string(encodedPreview)} {
		f.omits(shown, "often be bought", "550000", "5500 GP", `"guide"`, "half its rarity")
	}

	// Turning the policy off stops an open preview and charges nothing.
	stale := f.request(p, uuid.Nil)
	if recorder := f.withdraw(policy); recorder.Code != http.StatusNoContent {
		t.Fatalf("policy off: %d %s", recorder.Code, recorder.Body)
	}
	f.refused(stale, engine.ErrActionRefresh)
	f.unavailable(buy(offer.ID, "paid", "6000gp"), "is off")
	if offers := f.sheet().Economy.Offers; offers[0].PriceCP != 0 || !strings.Contains(offers[0].Unavailable, "is off") {
		t.Fatalf("offer with the policy off: %+v", offers)
	}
	policy = f.rule("magic-item-policy", `{}`)
	// A saved offer without the GM's price, or a price on Equipment, trades nothing.
	_, err = testPool.Exec(f.ctx, `UPDATE srd521_economy_records SET facts=facts-'price_cp' WHERE id=$1`, offer.ID)
	f.must(err)
	f.unavailable(buy(offer.ID, "paid", "6000gp"), "set no price")
	_, err = testPool.Exec(f.ctx, `UPDATE srd521_economy_records SET facts=facts||'{"price_cp":600000}' WHERE id=$1`, offer.ID)
	f.must(err)
	mundane := f.rule("offers", "%s", offerBody("sells", itemVariant("longsword", "standard"), ""))
	_, err = testPool.Exec(f.ctx, `UPDATE srd521_economy_records SET facts=facts||'{"price_cp":1}' WHERE id=$1`, mundane)
	f.must(err)
	f.unavailable(buy(mundane, "paid", "1cp"), "Only a magic-item offer")

	request := f.request(f.ready(buy(offer.ID, "paid", "6000gp")), uuid.Nil)
	f.rollsBack(request, "UPDATE items", "UPDATE srd521_economy_records", "INSERT items", "INSERT srd521_coin_receipts", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns")
	response := f.confirm(request)
	if response.Narrative != "Mira bought Armor, +1 (Plate Armor) at a price the GM set." {
		t.Fatalf("purchase: %+v", response)
	}
	f.wantHolding(srd521.Coins{GP: 1000})
	if f.count(`SELECT count(*) FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND name='Armor, +1 (Plate Armor)' AND rarity='rare' AND item_type='armor' AND NOT equipped AND quantity=1 AND properties->>'srd521_item'=$3 AND properties->>'srd521_base'=$4 AND NOT properties ? 'srd521_id'`, f.campaign, f.actor, armor, plate) != 1 {
		t.Fatal("the bought item was not stored once, inert")
	}
	bought := f.snapshot()
	if replay := f.confirm(request); replay.Narrative != response.Narrative || f.snapshot() != bought {
		t.Fatalf("replay paid again: %+v", replay)
	}
	conflicting := request
	conflicting.Intent.Coins = &srd521.CoinTender{Paid: srd521.Coins{GP: 5500}}
	f.refused(conflicting, engine.ErrActionIDConflict)
	f.omits(f.history(), "600000", "6000", "price_cp", "5500", "often be bought", policy.String())

	// A magic sale fetches the GM's price, never half of anything. The rarity
	// text restricts no location: this Legendary offer opens in a market.
	f.item("Potion of Healing", "consumable", `{"srd521_id":"potion-of-healing"}`, false, 2)
	buyer := f.rule("offers", "%s", offerBody("buys", potion, `,"price_cp":4000`))
	sell := func(coins string) string { return coinQuery(srd521.TradeSell, buyer.String(), "received", coins) }
	f.unavailable(sell("25gp"), "worth exactly 40 GP")
	f.unavailable(sell("50gp"), "worth exactly 40 GP")
	preview := f.ready(sell("40gp"))
	var target uuid.UUID
	for _, option := range preview.Targets {
		if option.UnavailableReason == "" {
			target = option.ID
		}
	}
	sale := f.request(preview, target)
	f.rollsBack(sale, "UPDATE items", "UPDATE srd521_economy_records", "INSERT srd521_coin_receipts", "INSERT turn_attempts", "INSERT session_logs", "UPDATE campaigns")
	second := sale
	second.ActionID = uuid.New()
	_, errs := f.race(sale, second)
	if (errs[0] == nil) == (errs[1] == nil) {
		t.Fatalf("racing sales: %v / %v", errs[0], errs[1])
	}
	for _, err := range errs {
		if err != nil && !errors.Is(err, engine.ErrActionRefresh) && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatalf("race error: %v", err)
		}
	}
	f.wantHolding(srd521.Coins{GP: 1040})
	if f.count(`SELECT quantity FROM items WHERE id=$1`, target) != 1 {
		t.Fatal("one potion should remain")
	}
	// The bought armor sells only to an offer naming the same base.
	otherBase := f.rule("offers", "%s", offerBody("buys", armor, `,"price_cp":100,"base":"`+itemVariant("breastplate", "standard")+`"`))
	f.unavailable(coinQuery(srd521.TradeSell, otherBase.String(), "received", "1gp"), "own nothing")
	f.rule("offers", "%s", offerBody("sells", itemVariant("sphere-of-annihilation", "standard"), `,"price_cp":100`))
	for _, offered := range f.sheet().Economy.Offers {
		if offered.Name == "Sphere of Annihilation" && offered.Unavailable != "" {
			t.Fatalf("location refused a legendary offer: %+v", offered)
		}
	}
}
