//go:build integration

package handlers_test

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A person at the character's side carries things for it, and hands them back
// (docs/help-in-fights.md).
func TestIntegrationCompanionsCarryThings(t *testing.T) {
	f := newStoryFixture(t)
	person := func(name string, here bool) (id uuid.UUID) {
		t.Helper()
		f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id) SELECT $1,$2,11,CASE WHEN $3 THEN current_location_id END FROM player_characters WHERE id=$4 RETURNING id`, f.campaign, name, here, f.actor).Scan(&id))
		return id
	}
	mara, away := person("Mara", true), person("Tom", false)
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES
 ($1,$2,'Potion of Healing','consumable','common',3,'{"srd521_id":"potion-of-healing"}'),
 ($1,$2,'Torch','misc','common',2,'{"srd521_id":"torch"}')`, f.campaign, f.actor)
	hands := func(name string, quantity int, to uuid.UUID) llm.ToolCall {
		return uses(domain.TakeItemTool, map[string]any{"name": name, "quantity": quantity, "to": to.String(), "reason": "To keep at hand"})
	}
	back := func(name string, quantity int, from uuid.UUID) llm.ToolCall {
		return uses(domain.GiveItemTool, map[string]any{"name": name, "quantity": quantity, "from": from.String(), "reason": "No longer needed"})
	}
	quantity := func(name string) (n int) {
		for _, item := range f.has(name) {
			n += item.quantity
		}
		return n
	}
	held := func(want ...string) {
		t.Helper()
		all, err := game.ReadHeldItems(t.Context(), testPool, f.campaign)
		f.must(err)
		if got := all[mara]; strings.Join(got, "; ") != strings.Join(want, "; ") {
			t.Fatalf("Mara carries %v, not %v", got, want)
		}
	}

	turn := f.say("I hand Mara two potions and a torch.", tells("She stows them.", hands("Potion of Healing", 2, mara), hands("Torch", 2, mara)))
	if data := resultOf(t, turn, domain.TakeItemTool); data["person"] != "Mara" || data["quantity"] != 2.0 {
		t.Fatalf("handed: %v", data)
	}
	if quantity("Potion of Healing") != 1 || quantity("Torch") != 0 {
		t.Fatalf("left: %d potions, %d torches", quantity("Potion of Healing"), quantity("Torch"))
	}
	held("Torch (x2)", "Potion of Healing (x2)")
	potion, err := game.PotionAtHand(t.Context(), testPool, f.campaign, f.actor, mara, false)
	if err != nil || potion == nil || potion.Quantity != 2 {
		t.Fatalf("her potion: %+v %v", potion, err)
	}

	for name, call := range map[string]llm.ToolCall{
		"somebody elsewhere":   hands("Potion of Healing", 1, away),
		"nobody":               hands("Potion of Healing", 1, uuid.New()),
		"held in hand":         hands("Longsword", 1, mara),
		"more than she has":    back("Potion of Healing", 3, mara),
		"not hers":             back("Rope", 1, mara),
		"from somebody else":   back("Torch", 1, away),
		"with a description":   uses(domain.GiveItemTool, map[string]any{"name": "Torch", "description": "A torch.", "from": mara.String(), "reason": "Back"}),
		"not an id":            uses(domain.TakeItemTool, map[string]any{"name": "Potion of Healing", "to": "Mara", "reason": "To keep"}),
		"a name and a listing": uses(domain.GiveItemTool, map[string]any{"name": "Torch", "equipment": "Torch", "from": mara.String(), "reason": "Back"}),
	} {
		t.Run(name, func(t *testing.T) { f.refused(call) })
	}
	held("Torch (x2)", "Potion of Healing (x2)")

	// The storyteller sees what she carries, and gets it back in parts.
	turn = f.say("I take one torch back.", tells("She hands it over.", back("Torch", 1, mara)))
	if !strings.Contains(strings.Join(f.model.systems, "\n"), "Mara (id: "+mara.String()+") (carries for the character: Torch (x2), Potion of Healing (x2))") {
		t.Error("the storyteller isn't told what Mara carries")
	}
	if data := resultOf(t, turn, domain.GiveItemTool); data["person"] != "Mara" || data["name"] != "Torch" || quantity("Torch") != 1 {
		t.Fatalf("back: %v", data)
	}
	held("Torch", "Potion of Healing (x2)")
	// The dead can be searched, but carry nothing new.
	f.exec(`UPDATE npcs SET alive=false,hp=0 WHERE id=$1`, mara)
	f.refused(hands("Torch", 1, mara))
	f.say("I search her pack.", tells("It is all there.", back("Potion of Healing", 2, mara), back("Torch", 1, mara)))
	if quantity("Potion of Healing") != 3 || quantity("Torch") != 2 {
		t.Fatalf("back: %d potions, %d torches", quantity("Potion of Healing"), quantity("Torch"))
	}
	held()
	var named int
	f.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM items WHERE campaign_id=$1 AND properties ? '`+game.ItemHolderKey+`'`, f.campaign).Scan(&named))
	if named != 0 {
		t.Errorf("%d returned items still name their holder", named)
	}
}

// A bought Potion of Healing is an ordinary one in a companion's hands: the proof of its
// purchase names the record of the buyer.
func TestIntegrationACompanionCarriesABoughtPotion(t *testing.T) {
	f := newStoryFixture(t)
	var mara, bought uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id) SELECT $1,'Mara',11,current_location_id FROM player_characters WHERE id=$2 RETURNING id`, f.campaign, f.actor).Scan(&mara))
	receipt, offer := uuid.New(), uuid.New()
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Potion of Healing','consumable','common',1,$3) RETURNING id`, f.campaign, f.actor,
		encodeJSON(t, map[string]any{"srd521_item": srd521.HealingPotionIdentity, "srd521_acquisition": map[string]any{"kind": "purchase", "receipt": receipt, "price_cp": 5000}})).Scan(&bought))
	facts, err := json.Marshal(game.OfferFacts{LocationID: uuid.New(), Direction: srd521.OfferSells, Identity: srd521.HealingPotionIdentity, PriceCP: 5000})
	f.must(err)
	f.exec(`INSERT INTO srd521_coin_receipts(action_id,campaign_id,character_id,kind,operands) VALUES($1,$2,$3,$4,$5)`, receipt, f.campaign, f.actor, srd521.TradeBuy, encodeJSON(t, map[string]any{
		"rules_version": "srd-5.2.1", "granted_item_id": bought, "price_cp": 5000, "intent": game.ActionIntent{ActorID: f.actor, Kind: srd521.TradeBuy, EntryID: offer.String()},
		"records": []game.EconomyRecord{{ID: offer, Kind: game.RecordOffer, Facts: facts}, {ID: uuid.New(), Kind: game.RecordMagicPolicy, Facts: json.RawMessage(`{}`)}},
	}))
	if potion, err := game.PotionAtHand(t.Context(), testPool, f.campaign, f.actor, uuid.Nil, false); err != nil || potion == nil || potion.ID != bought {
		t.Fatalf("the character's own: %+v %v", potion, err)
	}
	f.say("I give Mara the potion.", tells("She takes it.", uses(domain.TakeItemTool, map[string]any{"name": "Potion of Healing", "to": mara.String(), "reason": "For emergencies"})))
	if potion, err := game.PotionAtHand(t.Context(), testPool, f.campaign, f.actor, mara, false); err != nil || potion == nil || potion.ID != bought {
		t.Fatalf("hers: %+v %v", potion, err)
	}
}
