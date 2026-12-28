//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// rolledItems are the items whose kind or contents the dice decide when somebody finds or buys
// them, with the key of the record that keeps the roll.
var rolledItems = map[string]string{
	"Bag of Beans": srd521.ItemChargesKey, "Bead of Force": "", "Carpet of Flying": srd521.ItemSizeKey, "Deck of Illusions": srd521.ItemChargesKey, "Dragon Orb": "", "Dust of Dryness": srd521.ItemChargesKey,
	"Manual of Golems": srd521.ItemPartsKey, "Marvelous Pigments": srd521.ItemChargesKey, "Mysterious Deck": srd521.ItemPartsKey, "Necklace of Fireballs": srd521.ItemChargesKey,
	"Necklace of Prayer Beads": srd521.ItemPartsKey, "Robe of Useful Items": srd521.ItemPartsKey, "Sovereign Glue": srd521.ItemChargesKey, "Universal Solvent": srd521.ItemChargesKey,
}

// #2357: the storyteller gives such an item by its name alone, and the character can use it.
func TestIntegrationStoryGivesRolledItems(t *testing.T) {
	f := newPurseFixture(t)
	f.exec(`UPDATE player_characters SET level=17 WHERE id=$1`, f.actor)
	for name, key := range rolledItems {
		f.say("What else lies there?", tells("Something glints.", gives(name, 1)))
		given := f.has(name)
		if len(given) == 0 {
			t.Errorf("%s was not given", name)
			continue
		}
		rolledRecord(t, name, given[0].properties, key)
	}
}

// A shop rolls them when they are bought.
func TestIntegrationShopSellsRolledItems(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":900000}`)
	f.rule("magic-item-policy", `{}`)
	for name, key := range rolledItems {
		gift, found, err := srd521.MagicGiftNamed(name)
		if err != nil || !found {
			t.Fatalf("%s: %v", name, err)
		}
		offer := f.rule("offers", `{"location_id":%q,"direction":"sells","identity":%q,"price_cp":400000}`, f.market, gift.Item.Listing.Identity)
		f.confirm(f.request(f.ready(coinQuery(srd521.TradeBuy, offer.String(), "paid", "4000gp")), uuid.Nil))
		var properties string
		if err := testPool.QueryRow(t.Context(), `SELECT properties::text FROM items WHERE campaign_id=$1 AND properties->>'srd521_item'=$2`, f.campaign, gift.Item.Listing.Identity).Scan(&properties); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		rolledRecord(t, name, properties, key)
	}
}

// rolledRecord checks that the record of an item keeps what was rolled for it.
func rolledRecord(t *testing.T, name, properties, key string) {
	t.Helper()
	var fields map[string]any
	if err := json.Unmarshal([]byte(properties), &fields); err != nil {
		t.Fatal(err)
	}
	if key != "" && fields[key] == nil {
		t.Errorf("%s has no %s: %s", name, key, properties)
	}
	if m, ok := srd521.ReadMagicItem([]byte(properties)); !ok || !m.Playable() || m.Gives() == "" {
		t.Errorf("%s: %s", name, properties)
	}
}

// #2357 I27: the storyteller gives a Dust of Sneezing and Choking, and the player sees a Dust of
// Disappearance until somebody throws it.
func TestIntegrationSneezingDustPassesForDisappearance(t *testing.T) {
	f := newPurseFixture(t)
	turn := f.say("What is in the packet?", tells("A fine powder.", gives("Dust of Sneezing and Choking", 1)))
	dust := f.has("Dust of Disappearance")
	if len(dust) != 1 || len(f.has("Dust of Sneezing and Choking")) != 0 {
		t.Fatalf("given: %+v", dust)
	}
	if data := resultOf(t, turn, domain.GiveItemTool); data["name"] != "Dust of Disappearance" || !strings.Contains(encodeJSON(t, data["note"]), "Dust of Sneezing and Choking") {
		t.Fatalf("the storyteller hears %v", data)
	}
	if shown := encodeJSON(t, game.PlayerItemProperties([]byte(dust[0].properties))); strings.Contains(shown, "chok") || strings.Contains(shown, "false") || strings.Contains(shown, "sneez") {
		t.Fatalf("the player sees %s", shown)
	}
	f.say("I shake the packet.", tells("It rustles."))
	if !strings.Contains(strings.Join(f.model.systems, " "), "secretly a Dust of Sneezing and Choking") {
		t.Fatal("the storyteller doesn't remember which dust it is")
	}
}

// Nobody buys or takes an item whose magic is at work, or one that only a Hat of Many Spells
// lent.
func TestIntegrationItemsAtWorkStayWithTheirOwner(t *testing.T) {
	coins := newCoinFixture(t, fighterStats(t), `{"srd521_gold":1}`)
	coins.rule("magic-item-policy", `{}`)
	offer := coins.rule("offers", `{"location_id":%q,"direction":"buys","identity":%q,"price_cp":100}`, coins.market, itemVariant("wand-of-wonder", "standard"))
	story := newPurseFixture(t)
	for key, want := range map[string]string{
		`"srd521_fades_at":99999`:                "disappears within the hour",
		`"srd521_pending":{"spell":"fireball"}`:  "Magic is still coming out of it",
		`"srd521_open":true`:                     "Fold it up first",
		`"srd521_works_as":"feather-token-whip"`: "Its magic is still at work",
	} {
		properties := `{"srd521_id":"wand-of-wonder",` + key + `}`
		item := coins.item("Wand of Wonder", "misc", properties, false, 1)
		p := coins.preview(coinQuery(srd521.TradeSell, offer.String(), "received", "1gp"))
		if i := slices.IndexFunc(p.Targets, func(o game.ActionTarget) bool { return o.ID == item }); p.Available || i >= 0 && !strings.Contains(p.Targets[i].UnavailableReason, want) || i < 0 && !strings.Contains(p.Reason, want) {
			t.Errorf("%s: %q %+v", key, p.Reason, p.Targets)
		}
		if _, err := testPool.Exec(t.Context(), `DELETE FROM items WHERE id=$1`, item); err != nil {
			t.Fatal(err)
		}
		story.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties) VALUES($1,$2,'Wand of Wonder','misc','rare',$3::text::jsonb)`, story.campaign, story.actor, properties)
		story.refused(takes("Wand of Wonder", 1))
		story.exec(`DELETE FROM items WHERE campaign_id=$1 AND name='Wand of Wonder'`, story.campaign)
	}
}
