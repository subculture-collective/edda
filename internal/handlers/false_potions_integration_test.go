//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// falseHealing is a Potion of Poison the character takes for a Potion of Healing.
func (f *featureTable) falseHealing() uuid.UUID {
	f.t.Helper()
	name, properties := srd521.FalseHealing()
	return f.magic(name, "consumable", "common", encodeJSON(f.t, properties))
}

func (f *featureTable) itemName(item uuid.UUID) (name string) {
	f.t.Helper()
	f.must(testPool.QueryRow(f.t.Context(), `SELECT name FROM items WHERE id=$1`, item).Scan(&name))
	return name
}

// instancesOf are the instances of one condition the character has.
func (f *featureTable) instancesOf(condition string) (found []srd521.ConditionInstance) {
	f.t.Helper()
	var stats []byte
	f.must(testPool.QueryRow(f.t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	conditions, err := srd521.DecodeConditions(stats)
	f.must(err)
	if e, err := game.ReadEncounter(f.t.Context(), testPool, f.campaign); err == nil && e != nil && e.Status == "active" {
		conditions = e.Actors[slices.IndexFunc(e.Actors, func(a combat.EncounterActor) bool { return a.Player })].Conditions
	}
	for _, i := range conditions.Instances {
		if i.Condition == condition {
			found = append(found, i)
		}
	}
	return found
}

// #2357 I33: the storyteller gives a Potion of Poison, and the player sees a Potion of Healing
// until somebody drinks it.
func TestIntegrationPotionOfPoisonPassesForHealing(t *testing.T) {
	s := newPurseFixture(t)
	turn := s.say("What did the alchemist leave?", tells("Two red vials.", gives("Potion of Poison", 2)))
	vials := s.has("Potion of Healing")
	if len(vials) != 1 || vials[0].quantity != 2 || len(s.has("Potion of Poison")) != 0 {
		t.Fatalf("given: %+v", vials)
	}
	data := resultOf(t, turn, domain.GiveItemTool)
	if data["name"] != "Potion of Healing" || !strings.Contains(fmt.Sprint(data["gives"]), "4d6 Poison damage") || !strings.Contains(fmt.Sprint(data["note"]), "takes it for a Potion of Healing") {
		t.Fatalf("the storyteller hears %v", data)
	}
	if shown := encodeJSON(t, game.PlayerItemProperties([]byte(vials[0].properties))); strings.Contains(shown, "false") || strings.Contains(shown, "poison") {
		t.Fatalf("the player sees %s", shown)
	}
	s.say("I hold one up to the light.", tells("It glimmers."))
	if !strings.Contains(strings.Join(s.model.systems, " "), "secretly a Potion of Poison") {
		t.Fatal("the storyteller doesn't remember which potion it is")
	}

	f := &featureTable{spatialFixture: s.spatialFixture, faces: s.faces}
	potion := vials[0].id
	has(t, strings.Join(f.previewIntent(game.ActionIntent{Kind: srd521.ConsumableUse, EntryID: potion.String()}).Options, " "), "drink a Potion of Healing", "regains 2d4 + 2 Hit Points")
	before := f.hp()
	result := f.act(srd521.ConsumableUse, potion.String(), f.actor, 1, 1, 1, 1, 2)
	playerText(t, result.Narrative)
	has(t, result.Narrative, "drinks a Potion of Healing, but it is a Potion of Poison", "takes 4 Poison damage (1 + 1 + 1 + 1)", "Constitution saving throw", "against DC 13", "Poisoned condition for 1 hour", "1 left")
	if f.hp() != before-4 || f.itemName(potion) != "Potion of Poison" || f.quantity(potion) != 1 {
		t.Fatalf("%d of %d HP, %s", f.hp(), before, f.itemName(potion))
	}
	if sick := f.instancesOf(srd521.ConditionPoisoned); len(sick) != 1 || sick[0].Until != f.clock()+3600 {
		t.Fatalf("poisoned: %+v", sick)
	}
	// What is left is known for what it is.
	p := f.previewIntent(game.ActionIntent{Kind: srd521.ConsumableUse, EntryID: potion.String()})
	has(t, strings.Join(p.Options, " "), "drink a Potion of Poison", "4d6 Poison damage")
	if !p.Available || len(p.Targets) != 1 || p.SceneForm != nil {
		t.Fatalf("known: %+v", p)
	}
}

// In a fight a Potion of Poison that nobody recognized goes to anybody, and a known one only to
// its owner or to somebody who can't refuse it.
func TestIntegrationPotionOfPoisonInAFight(t *testing.T) {
	f := newPotionTable(t)
	f.aimWolf(5)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	f.toughens()
	before := f.foeHP()
	known := f.potion(srd521.PotionOfPoisonID, "standard")
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.ConsumableUse, EntryID: known.String()}); !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.actor {
		t.Fatalf("an awake Wolf drinks poison: %+v", p.Targets)
	}
	vial := f.falseHealing()
	result := f.act(srd521.ConsumableUse, vial.String(), f.target, 2, 2, 2, 2, 3)
	playerText(t, result.Narrative)
	has(t, result.Narrative, "a Potion of Healing, but it is a Potion of Poison", "takes 8 Poison damage", "has the Poisoned condition for 1 hour")
	foe := f.encounter().Actors[slices.IndexFunc(f.encounter().Actors, func(a combat.EncounterActor) bool { return a.ID == f.target })]
	if f.foeHP() != before-8 || !foe.Has(srd521.ConditionPoisoned) || f.owned(vial) || f.encounter().Budget.BonusAction {
		t.Fatalf("%d HP, %+v", f.foeHP(), foe.Conditions)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		at := slices.IndexFunc(e.Actors, func(a combat.EncounterActor) bool { return a.ID == f.target })
		e.Actors[at].Conditions.Incapacitated = true
		return nil
	})
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.ConsumableUse, EntryID: known.String()}); len(p.Targets) != 2 {
		t.Fatalf("a helpless Wolf: %+v", p.Targets)
	}
}

// Identify tells a Potion of Poison from a Potion of Healing.
func TestIntegrationIdentifyFindsPoison(t *testing.T) {
	f := newWizardCastTable(t, srd521.IdentifySpell)
	f.item("Pearl", `{"srd521_id":"`+srd521.IdentifyPearlID+`","value_gp":100}`, false)
	vial := f.falseHealing()
	result := f.roll(f.request(f.previewIntent(castIntent(srd521.IdentifySpell, 1)), vial))
	has(t, result.Narrative, "Potion of Poison: It passes for a Potion of Healing, but whoever drinks it takes 4d6 Poison damage", "No Attunement required")
	if f.itemName(vial) != "Potion of Poison" {
		t.Fatalf("still a %s", f.itemName(vial))
	}
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.ConsumableUse, EntryID: vial.String()}); !strings.Contains(strings.Join(p.Options, " "), "drink a Potion of Poison") {
		t.Fatalf("preview: %+v", p.Options)
	}
}

// A Philter of Love charms its drinker with the first creature it sees: somebody who is there,
// or the first foe of a fight that begins within 10 minutes.
func TestIntegrationPhilterOfLove(t *testing.T) {
	t.Run("company", func(t *testing.T) {
		s := newSceneTable(t, "fighter", 5, false, nil)
		s.meets("Bram", "Cora")
		philter := s.potion(srd521.PhilterOfLoveID, "standard")
		if p := s.offered(use(philter)); !p.Available || p.SceneForm == nil || p.SceneForm.Spell != game.SceneCompany {
			t.Fatalf("alone: %+v", p)
		}
		s.near(30, "Cora")
		has(t, s.featureTable.act(srd521.ItemUse, philter.String(), uuid.Nil).Narrative, "sees: Cora.", "is Charmed by Cora for 1 hour")
		love := s.instancesOf(srd521.ConditionCharmed)
		if len(love) != 1 || love[0].Creator != s.names["Cora"].String() || love[0].Until != s.clock()+3600 || s.livePotions() != 0 {
			t.Fatalf("charmed: %+v", love)
		}
		s.passes(3600)
		if love = s.instancesOf(srd521.ConditionCharmed); len(love) != 0 {
			t.Fatalf("after an hour: %+v", love)
		}
	})
	t.Run("fight", func(t *testing.T) {
		f := newPotionFight(t)
		philter := f.potion(srd521.PhilterOfLoveID, "standard")
		has(t, f.act(srd521.ItemUse, philter.String(), uuid.Nil).Narrative, "The Philter of Love turns to the first creature")
		if love := f.instancesOf(srd521.ConditionCharmed); len(love) != 1 || love[0].Creator != f.target.String() {
			t.Fatalf("charmed: %+v", love)
		}
		if p := f.previewIntent(attackIntent(f.weapon)); p.Available || !strings.Contains(p.Reason, "harmed") {
			t.Fatalf("attacks its love: %+v", p)
		}
	})
	t.Run("waits for a fight", func(t *testing.T) {
		f := newPotionTable(t)
		f.monkWolfFoe(5)
		philter := f.potion(srd521.PhilterOfLoveID, "standard")
		has(t, f.act(srd521.ItemUse, philter.String(), uuid.Nil).Narrative, "will be Charmed for 1 hour by the next creature they see within 10 minutes")
		if f.livePotions() != 1 || len(f.instancesOf(srd521.ConditionCharmed)) != 0 {
			t.Fatal("it did not wait")
		}
		has(t, f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1).Narrative, "The Philter of Love turns to the first creature")
		if f.livePotions() != 0 || len(f.instancesOf(srd521.ConditionCharmed)) != 1 {
			t.Fatal("not charmed")
		}
	})
}

// A Potion of Longevity takes years off a body, and each later one is likelier to add them.
func TestIntegrationPotionOfLongevity(t *testing.T) {
	f := newPotionTable(t)
	drink := func(faces ...int) string {
		return f.act(srd521.ItemUse, f.potion(srd521.PotionOfLongevityID, "standard").String(), uuid.Nil, faces...).Narrative
	}
	has(t, drink(3), "grows 9 years younger, though never younger than 13")
	has(t, drink(10, 6), "ages by 12 years (10 on 1d100 against a 10 percent chance to age)")
	var stats []byte
	f.must(testPool.QueryRow(t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	if body := srd521.ReadLongevity(stats); body.Drunk != 2 || body.Years != 3 {
		t.Fatalf("body: %+v", body)
	}
	if !slices.ContainsFunc(f.sheet().Capabilities, func(c srd521.Capability) bool { return strings.Contains(c.Label, "the body is 3 years older") }) {
		t.Fatal("the sheet doesn't say it")
	}
}

// The storyteller gives magic ammunition by the bundle.
func TestIntegrationStoryGivesMagicAmmunition(t *testing.T) {
	f := newPurseFixture(t)
	f.say("What is in the quiver?", tells("Twenty bright arrows.", gives("+1 Arrows", 20)))
	arrows := f.has("+1 Arrows")
	if len(arrows) != 1 || arrows[0].quantity != 20 {
		t.Fatalf("given: %+v", arrows)
	}
	var properties map[string]any
	f.must(json.Unmarshal([]byte(arrows[0].properties), &properties))
	if properties["srd521_base"] == nil {
		t.Fatalf("record: %v", properties)
	}
	f.refused(gives("+1 Arrows", 21))
}

// A shop's Ring of Resistance and Ammunition of Slaying roll what they are for when they are
// bought.
func TestIntegrationShopRollsWhatItSells(t *testing.T) {
	f := newCoinFixture(t, fighterStats(t), `{"srd521_gold":90000}`)
	f.rule("magic-item-policy", `{}`)
	buy := func(identity, extra string) (name string, properties map[string]any, quantity int) {
		t.Helper()
		offer := f.rule("offers", `{"location_id":%q,"direction":"sells","identity":%q,"price_cp":400000%s}`, f.market, identity, extra)
		p := f.ready(coinQuery(srd521.TradeBuy, offer.String(), "paid", "4000gp"))
		if !strings.Contains(strings.Join(p.Options, " "), "is rolled when you buy it") {
			t.Fatalf("preview: %+v", p.Options)
		}
		request := f.request(p, uuid.Nil)
		has(t, f.confirm(request).Narrative, "It is recorded as ")
		var raw []byte
		f.must(testPool.QueryRow(t.Context(), `SELECT name,properties,quantity FROM items WHERE campaign_id=$1 AND properties->>'srd521_item'=$2`, f.campaign, identity).Scan(&name, &raw, &quantity))
		f.must(json.Unmarshal(raw, &properties))
		return name, properties, quantity
	}
	name, ring, quantity := buy(itemVariant("ring-of-resistance", "standard"), "")
	if kind, _ := ring[srd521.ItemResistanceKey].(string); kind == "" || quantity != 1 || !strings.Contains(strings.ToLower(name), kind) {
		t.Fatalf("ring: %s %v", name, ring)
	}
	name, arrows, quantity := buy(itemVariant("ammunition-of-slaying", "standard"), `,"base":"`+srd521.AmmunitionVariantPrefix+`arrows"`)
	if kind, _ := arrows[srd521.ItemSlaysKey].(string); kind == "" || quantity != 10 || !strings.HasSuffix(name, "Slaying") {
		t.Fatalf("arrows: %s ×%d %v", name, quantity, arrows)
	}
	name, gate, _ := buy(itemVariant(srd521.CubicGateID, "standard"), "")
	if sides, _ := gate[srd521.ItemPlanesKey].([]any); name != "Cubic Gate" || len(sides) != 6 || sides[0] != srd521.MaterialPlane {
		t.Fatalf("gate: %s %v", name, gate)
	}
}
