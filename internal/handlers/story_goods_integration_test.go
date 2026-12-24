//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// newPurseFixture is the story fixture with 10 GP in a purse.
func newPurseFixture(t *testing.T) *storyFixture {
	f := newStoryFixture(t)
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties) VALUES($1,$2,'Coin Pouch (10 GP)','misc','common','{"srd521_gold":10}')`, f.campaign, f.actor)
	return f
}

func (f *storyFixture) coins() srd521.Coins {
	f.t.Helper()
	holding, reason, err := game.ReadCoinHolding(f.t.Context(), testPool, f.campaign, f.actor, false)
	f.must(err)
	if holding == nil {
		f.t.Fatal(reason)
	}
	return holding.Coins
}

func (f *storyFixture) sheet() *srd521.SheetEconomy {
	f.t.Helper()
	_, pc, err := game.ReadActionSnapshot(f.t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	sheet, err := game.ReadSheetEconomy(f.t.Context(), testPool, f.campaign, pc)
	f.must(err)
	return sheet
}

// offered is the open offer of one item, in one direction, on the sheet.
func (f *storyFixture) offered(direction, name string) *srd521.SheetOffer {
	f.t.Helper()
	offers := f.sheet().Offers
	at := slices.IndexFunc(offers, func(offer srd521.SheetOffer) bool { return offer.Direction == direction && offer.Name == name })
	if at < 0 {
		return nil
	}
	return &offers[at]
}

func (f *storyFixture) goods() (names []string) {
	f.t.Helper()
	for _, offer := range f.sheet().Offers {
		names = append(names, offer.Direction+" "+offer.Name)
	}
	slices.Sort(names)
	return names
}

func (f *storyFixture) planned(kind, entry string) *game.ActionPreview {
	f.t.Helper()
	c, pc, err := game.ReadActionSnapshot(f.t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	a, err := game.PrepareStoredAction(f.t.Context(), testPool, c, pc, game.ActionIntent{ActorID: f.actor, Kind: kind, EntryID: entry}, false)
	f.must(err)
	return a.Preview
}

// trade confirms a coin action with the coins the preview suggests.
func (f *storyFixture) trade(kind, entry string, target uuid.UUID) *engine.TurnResult {
	f.t.Helper()
	p := f.planned(kind, entry)
	if !p.Available {
		f.t.Fatalf("%s: %s", kind, p.Reason)
	}
	result, err := f.storyEngine().ConfirmAction(f.t.Context(), f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: target})
	f.must(err)
	return result
}

type carried struct {
	id         uuid.UUID
	quantity   int
	itemType   string
	properties string
}

// has lists the character's items of one name.
func (f *storyFixture) has(name string) (items []carried) {
	f.t.Helper()
	rows, err := testPool.Query(f.t.Context(), `SELECT id,quantity,item_type,properties::text FROM items WHERE player_character_id=$1 AND name=$2 ORDER BY created_at,id`, f.actor, name)
	f.must(err)
	defer rows.Close()
	for rows.Next() {
		var i carried
		f.must(rows.Scan(&i.id, &i.quantity, &i.itemType, &i.properties))
		items = append(items, i)
	}
	f.must(rows.Err())
	return items
}

func asksPay(gp, sp int, label string) llm.ToolCall {
	return uses(domain.AskPaymentTool, map[string]any{"gp": gp, "sp": sp, "label": label})
}

func offers(sells, buys []any) llm.ToolCall {
	return uses(domain.OfferGoodsTool, map[string]any{"sells": sells, "buys": buys})
}

func gives(equipment string, quantity int) llm.ToolCall {
	return uses(domain.GiveItemTool, map[string]any{"equipment": equipment, "quantity": quantity, "reason": "From the ferryman"})
}

func takes(name string, quantity int) llm.ToolCall {
	return uses(domain.TakeItemTool, map[string]any{"name": name, "quantity": quantity, "reason": "Left with the ferryman"})
}

// The storyteller names a price, and the player pays it on the sheet with coins
// the server picks.
func TestIntegrationStoryAsksAPayment(t *testing.T) {
	f := newPurseFixture(t)
	turn := f.say("What does the crossing cost?", tells("\"Five silver,\" says the ferryman.", asksPay(0, 5, "the ferry crossing")))
	if data := resultOf(t, turn, domain.AskPaymentTool); data["price"] != "5 SP" || data["label"] != "the ferry crossing" || len(turn.Choices) != 0 {
		t.Fatalf("asked: %v, choices %v", data, turn.Choices)
	}
	charge := f.sheet().Charge
	if charge == nil || !charge.Story || charge.PriceCP != 50 || charge.Label != "the ferry crossing" {
		t.Fatalf("on the sheet: %+v", charge)
	}

	paid := f.trade(srd521.CoinPayment, charge.ID, uuid.Nil)
	if paid.Narrative != "Mira paid 5 SP: the ferry crossing." || f.coins() != (srd521.Coins{GP: 9, SP: 5}) || f.sheet().Charge != nil {
		t.Fatalf("paid: %q, holding %v, charge %+v", paid.Narrative, f.coins(), f.sheet().Charge)
	}
	f.say("I step aboard.")
	if strings.Contains(f.model.systems[0], "## Asked Payment") {
		t.Errorf("a paid price is still open: %s", f.model.systems[0])
	}
}

// Whoever writes on without paying leaves the price behind, unless the
// storyteller asks again.
func TestIntegrationStoryPaymentLapses(t *testing.T) {
	f := newPurseFixture(t)
	f.say("What does the crossing cost?", tells("\"Five silver.\"", asksPay(0, 5, "the ferry crossing")))
	first := f.sheet().Charge.ID
	f.say("Too much. Three?", tells("\"Four, and that's my last word.\"", asksPay(0, 4, "the ferry crossing")))
	if !strings.Contains(f.model.systems[0], "You asked the player to pay 5 SP: the ferry crossing.") {
		t.Errorf("system: %s", f.model.systems[0])
	}
	if charge := f.sheet().Charge; charge == nil || charge.PriceCP != 40 || charge.ID == first {
		t.Fatalf("asked again: %+v", charge)
	}
	if p := f.planned(srd521.CoinPayment, first); p.Available {
		t.Fatal("the first price can still be paid")
	}
	f.say("I walk away.")
	if charge := f.sheet().Charge; charge != nil || f.coins() != (srd521.Coins{GP: 10}) {
		t.Fatalf("after walking away: %+v, %v", charge, f.coins())
	}

	// Coins worth less, and a payment beside a check or a fight.
	f.refused(asksPay(11, 0, "a horse"))
	turn := f.say("I pay and look around.", tells("The ferryman holds out a hand.", asksPay(0, 5, "the ferry crossing"), stages(newFoe("Reed Wolf", "wolf"))), tells("The ferryman holds out a hand."), tells("The ferryman holds out a hand."))
	if !slices.Equal(applied(turn), []string{domain.AskPaymentTool}) || f.staged() != nil {
		t.Fatalf("a price and a fight in one turn: %v", applied(turn))
	}
	f.say("I leave.")

	// The owner's own charge isn't the storyteller's to replace.
	owned, err := f.storyEngine().OpenCharge(t.Context(), f.campaign, testUserID, f.actor, game.ChargeFacts{PriceCP: 700, Label: "a fine"})
	f.must(err)
	f.refused(asksPay(0, 5, "the ferry crossing"))
	if charge := f.sheet().Charge; charge == nil || charge.ID != owned.ID.String() || charge.Story {
		t.Fatalf("the owner's charge: %+v", charge)
	}
}

// A shop the storyteller opened sells and buys at listed prices until it
// closes.
func TestIntegrationStoryOpensAShop(t *testing.T) {
	f := newPurseFixture(t)
	turn := f.say("What do you have?", tells("Ropes and torches crowd the shelves.", offers([]any{"Ropes", "a torch", "Torch", "Vorpal Sword"}, []any{"longsword"})))
	data := resultOf(t, turn, domain.OfferGoodsTool)
	if sells := data["sells"].([]any); len(sells) != 2 || sells[0].(map[string]any)["price"] != "1 GP" || len(data["left_out"].([]any)) != 1 {
		t.Fatalf("offered: %v", data)
	}
	if got := f.goods(); !slices.Equal(got, []string{"buys Longsword", "sells Rope", "sells Torch"}) {
		t.Fatalf("on the sheet: %v", got)
	}
	rope := f.offered("sells", "Rope")
	if !rope.Story {
		t.Fatalf("offer: %+v", rope)
	}
	// The shop has more than one.
	for range 2 {
		f.trade(srd521.TradeBuy, rope.ID, uuid.Nil)
	}
	if ropes := f.has("Rope"); len(ropes) != 2 || f.coins() != (srd521.Coins{GP: 8}) {
		t.Fatalf("bought: %+v, holding %v", ropes, f.coins())
	}
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, f.weapon)
	f.trade(srd521.TradeSell, f.offered("buys", "Longsword").ID, f.weapon)
	if len(f.has("Longsword")) != 0 || f.coins() != (srd521.Coins{GP: 15, SP: 5}) {
		t.Fatalf("sold: %+v, holding %v", f.has("Longsword"), f.coins())
	}

	// The offer outlives the turn, and a new one replaces it. The owner's own
	// offers stay.
	owned, err := f.storyEngine().OpenOffer(t.Context(), f.campaign, testUserID, game.OfferFacts{LocationID: *f.here(), Direction: srd521.OfferSells, Identity: srd521.EquipmentIdentityForSlug("dagger")})
	f.must(err)
	f.say("Anything else?", tells("He lifts a lamp.", offers([]any{"Torch", "Lamp"}, nil)))
	if !strings.Contains(f.model.systems[0], "Sold here: Rope (1 GP), Torch (1 CP)\nBought here from the character: Longsword (7 GP, 5 SP)") {
		t.Errorf("system: %s", f.model.systems[0])
	}
	if got := f.goods(); !slices.Equal(got, []string{"sells Dagger", "sells Lamp", "sells Torch"}) {
		t.Fatalf("replaced: %v", got)
	}
	f.refused(offers([]any{"Vorpal Sword"}, nil))
	f.say("Good night.", tells("He bars the door.", offers([]any{}, []any{})))
	if got := f.goods(); !slices.Equal(got, []string{"sells Dagger"}) || f.offered("sells", "Dagger").ID != owned.ID.String() {
		t.Fatalf("closed: %v", got)
	}
}

// Priced spell components are goods with their worth in their name.
func TestIntegrationStoryTradesSpellComponents(t *testing.T) {
	f := newPurseFixture(t)
	f.exec(`UPDATE items SET properties='{"srd521_gold":500}' WHERE player_character_id=$1 AND properties ? 'srd521_gold'`, f.actor)
	turn := f.say("What does the apothecary have?", tells("Smoke and spice.", offers([]any{"a pearl worth 100 GP", "Incense", "Pearl (5 GP)"}, []any{"Pearl (100 GP)", "Incense"})))
	data := resultOf(t, turn, domain.OfferGoodsTool)
	if sells := data["sells"].([]any); len(sells) != 2 || sells[0].(map[string]any)["name"] != "Pearl (100 GP)" || sells[1].(map[string]any)["price"] != "10 GP" || len(data["left_out"].([]any)) != 1 {
		t.Fatalf("offered: %v", data)
	}
	pearl := f.offered("sells", "Pearl (100 GP)")
	if p := f.planned(srd521.TradeBuy, pearl.ID); !p.Available || !strings.Contains(p.Options[0], "component for spells") || slices.ContainsFunc(p.SourceIDs, func(id string) bool { return !strings.HasPrefix(id, "srd-5.2.1:") }) {
		t.Fatalf("preview: %+v", p)
	}
	if bought := f.trade(srd521.TradeBuy, pearl.ID, uuid.Nil); bought.Narrative != "Mira bought Pearl (100 GP)." {
		t.Fatal(bought.Narrative)
	}
	f.trade(srd521.TradeBuy, f.offered("sells", "Incense (10 GP)").ID, uuid.Nil)
	got := f.has("Pearl (100 GP)")
	if len(got) != 1 || !strings.Contains(got[0].properties, `"srd521_id": "pearl"`) || !strings.Contains(got[0].properties, `"value_gp": 100`) || strings.Contains(got[0].properties, "srd521_item") || f.coins() != (srd521.Coins{GP: 390}) {
		t.Fatalf("bought: %+v, holding %v", got, f.coins())
	}
	// A gem keeps its full value; incense fetches half.
	if sold := f.trade(srd521.TradeSell, f.offered("buys", "Pearl (100 GP)").ID, got[0].id); sold.Narrative != "Mira sold Pearl (100 GP) for its full value." {
		t.Fatal(sold.Narrative)
	}
	if sold := f.trade(srd521.TradeSell, f.offered("buys", "Incense (10 GP)").ID, f.has("Incense (10 GP)")[0].id); sold.Narrative != "Mira sold Incense (10 GP) for half its listed price." || f.coins() != (srd521.Coins{GP: 495}) {
		t.Fatalf("%s holding %v", sold.Narrative, f.coins())
	}

	// A gift is the same goods, within the worth a gift can have.
	f.say("I take the sticks.", tells("She hands them over.", gives("Divinatory tokens", 1)))
	if tokens := f.has("Divinatory tokens (25 GP)"); len(tokens) != 1 || !strings.Contains(tokens[0].properties, `"value_gp": 25`) {
		t.Fatalf("given: %+v", tokens)
	}
	f.refused(gives("Diamond (25,000 GP)", 1))
	f.refused(gives("Sapphire", 2))
	f.say("I leave them.", tells("They stay on the table.", takes("Divinatory tokens (25 GP)", 1)))
	if len(f.has("Divinatory tokens (25 GP)")) != 0 {
		t.Fatal("the tokens are still there")
	}
}

func (f *storyFixture) here() *uuid.UUID {
	f.t.Helper()
	_, pc, err := game.ReadActionSnapshot(f.t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	return pc.CurrentLocationID
}

// Items the storyteller gives are the items the sheet already knows.
func TestIntegrationStoryGivesItems(t *testing.T) {
	f := newPurseFixture(t)
	letter := uses(domain.GiveItemTool, map[string]any{"name": "Sealed letter", "description": "Red wax, a heron's crest.", "reason": "Pressed into your hand"})
	turn := f.say("I take them.", tells("He hands them over.", gives("daggers", 2), gives("Arrows", 20), gives("Healing Potion", 1), letter))
	if len(turn.AppliedToolCalls) != 4 {
		t.Fatalf("applied: %v", applied(turn))
	}
	for name, want := range map[string]carried{
		"Dagger":            {quantity: 2, itemType: "weapon", properties: `{"srd521_id": "dagger"}`},
		"Arrows":            {quantity: 20, itemType: "misc", properties: `{"srd521_id": "arrows"}`},
		"Potion of Healing": {quantity: 1, itemType: "consumable", properties: `{"srd521_id": "potion-of-healing"}`},
		"Sealed letter":     {quantity: 1, itemType: "quest", properties: `{"srd521_story_item": true}`},
	} {
		items := f.has(name)
		if len(items) != 1 {
			t.Fatalf("%s: %+v", name, items)
		}
		got := items[0]
		got.id = uuid.Nil
		if got != want {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if changes := turn.StateChanges; !slices.ContainsFunc(changes, func(change engine.StateChange) bool {
		return change.Field == "created" && change.EntityID == f.has("Sealed letter")[0].id
	}) {
		t.Errorf("state changes: %+v", changes)
	}
	// The potion works as any other does.
	f.exec(`UPDATE player_characters SET hp=2 WHERE id=$1`, f.actor)
	if p := f.planned(srd521.ConsumableUse, f.has("Potion of Healing")[0].id.String()); !p.Available {
		t.Errorf("drink: %s", p.Reason)
	}
	for name, call := range map[string]llm.ToolCall{
		"not on the list": gives("Vorpal Sword", 1),
		"too much":        gives("Plate Armor", 1),
		"too many":        gives("Torch", 11),
		"armor in a pile": gives("Leather Armor", 2),
		"a listed name":   uses(domain.GiveItemTool, map[string]any{"name": "Longsword", "description": "It burns with cold fire.", "reason": "Found"}),
	} {
		t.Run(name, func(t *testing.T) { f.refused(call) })
	}
	var receipts int
	f.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM srd521_coin_receipts WHERE campaign_id=$1 AND kind=$2`, f.campaign, game.StoryItemReceipt).Scan(&receipts))
	if receipts != 4 {
		t.Errorf("%d receipts", receipts)
	}
}

// Food and water from the story count for the day, and the character still
// knows what they carry.
func TestIntegrationStoryGivesFood(t *testing.T) {
	f := newStoryFixture(t)
	build, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	f.must(err)
	stats, err := build.Stats()
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=jsonb_set($2::jsonb,'{srd521_size}','"medium"'),hp=10,max_hp=10 WHERE id=$1`, f.actor, string(stats))
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, f.weapon)
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,8,0,0) ON CONFLICT(campaign_id) DO NOTHING`, f.campaign)
	f.say("I accept.", tells("She packs you food.", gives("Rations", 3), uses(domain.GiveItemTool, map[string]any{"name": "Ferry token", "description": "A lead disc.", "reason": "For the way back"})))
	_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	weight, reason, err := game.ReadPCCarry(t.Context(), testPool, pc, 0, false)
	f.must(err)
	// The Longsword and the food: the token weighs nothing.
	if weight == nil || weight.Current != srd521.WholePounds(9) {
		t.Fatalf("carried weight: %+v %s", weight, reason)
	}
	f.say("And water?", tells("She fills a skin for you.", gives("Waterskin", 1)))
	scene, err := f.storyEngine().RulingScene(t.Context(), f.campaign, testUserID, f.actor)
	f.must(err)
	if day := scene.Nutrition; day == nil || len(day.Rations) != 1 || day.Rations[0].Quantity != 3 || len(day.Waterskins) != 1 {
		t.Fatalf("the day's food: %+v", scene.Nutrition)
	}
}

// What the player gives away or drops leaves the inventory, unless the sheet
// has a say in it.
func TestIntegrationStoryTakesItems(t *testing.T) {
	f := newPurseFixture(t)
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES
 ($1,$2,'Torch','misc','common',5,'{"srd521_id":"torch"}'),
 ($1,$2,'Moon Ring','misc','rare',1,'{}')`, f.campaign, f.actor)
	turn := f.say("I leave him two torches.", tells("He nods.", takes("torches", 2)))
	if data := resultOf(t, turn, domain.TakeItemTool); data["name"] != "Torch" || data["quantity"] != 2.0 || f.has("Torch")[0].quantity != 3 {
		t.Fatalf("taken: %v, left %+v", data, f.has("Torch"))
	}
	for name, call := range map[string]llm.ToolCall{
		"held":       takes("Longsword", 1),
		"coins":      takes("Coin Pouch (10 GP)", 1),
		"magic":      takes("Moon Ring", 1),
		"too many":   takes("Torch", 4),
		"not theirs": takes("Rope", 1),
	} {
		t.Run(name, func(t *testing.T) { f.refused(call) })
	}
	f.say("And the rest.", tells("He lights one.", takes("Torch", 3)))
	if left := f.has("Torch"); len(left) != 0 {
		t.Fatalf("left: %+v", left)
	}
	if len(f.has("Longsword")) != 1 || len(f.has("Moon Ring")) != 1 || f.coins() != (srd521.Coins{GP: 10}) {
		t.Fatal("a refused call took something")
	}
}
