//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// packs is putting exactly these things into a container.
func packs(bag uuid.UUID, items ...uuid.UUID) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.BackpackStore, EntryID: bag.String(), Load: &game.LoadSelection{Items: items, Animals: []uuid.UUID{}}}
}

// container gives the character an empty magic container.
func (f *featureTable) container(id string) uuid.UUID {
	f.t.Helper()
	return f.magic(id, "misc", "uncommon", boughtMagic(id, "standard", ""))
}

// packed is what lies in a container.
func (f *featureTable) packed(bag uuid.UUID) string {
	f.t.Helper()
	return f.text(`SELECT coalesce(string_agg(i.name,', ' ORDER BY i.name),'') FROM items b JOIN items i ON b.properties->'srd521_backpack_contents' ? i.id::text WHERE b.id=$1`, bag)
}

func (f *featureTable) packsUp(bag uuid.UUID, items ...uuid.UUID) string {
	f.t.Helper()
	_, result := f.spatialFixture.confirm(f.offered(packs(bag, items...)))
	return result.Narrative
}

// #2357 I39: a Bag of Holding takes more than any pack, always weighs the same, and gives up
// one thing for a Utilize action in a fight.
func TestIntegrationBagOfHolding(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	bag := s.container(srd521.BagOfHoldingID)
	chest := s.item("Chest", `{"srd521_item":"`+srd521.EquipmentIdentityForSlug("chest")+`"}`, false)
	sword := s.magic("+1 Longsword", "weapon", "uncommon", boughtMagic("weapon-1-2-or-3", "plus-1", "longsword"))
	ring := s.magic("Ring of Jumping", "misc", "uncommon", boughtMagic("ring-of-jumping", "standard", ""))
	pole := s.item("Pole", `{"srd521_item":"`+srd521.EquipmentIdentityForSlug("pole")+`"}`, false)
	s.refused(packs(bag, pole), "It is too long to pack.")
	has(t, s.packsUp(bag, chest, sword, ring), "You pack the Bag of Holding:", "Chest", "Longsword", "Ring of Jumping")

	s.meets("Fang")
	s.against(20, map[string]string{"Fang": "wolf"})
	s.sturdy("Fang")
	s.refused(packs(bag, ring), "one thing out of a container at a time")
	s.refused(packs(bag, chest, sword, ring, pole), "one thing out of a container at a time")
	p := s.offered(packs(bag, chest, ring))
	if len(p.Costs) != 1 || p.Costs[0].ResourceID != "utilize-action" {
		t.Fatal(p.Costs)
	}
	has(t, s.packsUp(bag, chest, ring), "You take the +1 Longsword out of the Bag of Holding.")
	if s.encounter().Budget.Action {
		t.Fatal("the action is still there")
	}
	s.refused(packs(bag, chest), "")
	if got := s.packed(bag); got != "Chest, Ring of Jumping" {
		t.Fatal(got)
	}
}

// What somebody wants from a Handy Haversack lies on top.
func TestIntegrationHandyHaversack(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	bag := s.container(srd521.HandyHaversackID)
	rope, torch := s.gear("rope", 1), s.gear("torch", 5)
	s.packsUp(bag, rope, torch)
	s.meets("Fang")
	s.against(20, map[string]string{"Fang": "wolf"})
	s.sturdy("Fang")
	if p := s.offered(packs(bag, rope)); len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatal(p.Costs)
	}
	s.packsUp(bag, rope)
	if b := s.encounter().Budget; b.BonusAction || !b.Action {
		t.Fatalf("%+v", b)
	}
	if p := s.offered(packs(bag)); len(p.Costs) != 1 || p.Costs[0].ResourceID != "utilize-action" {
		t.Fatal(p.Costs)
	}
	s.packsUp(bag)
	if got := s.packed(bag); got != "" {
		t.Fatal(got)
	}
}

// Weapons are drawn out of an Efficient Quiver, and it holds Arrows beside Bolts.
func TestIntegrationEfficientQuiver(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	quiver := s.container(srd521.EfficientQuiverID)
	weapon := func(slug string) uuid.UUID {
		return s.magic(slug, "weapon", "common", `{"srd521_id":"`+slug+`"}`)
	}
	staff, spear, dagger := weapon("quarterstaff"), weapon("spear"), weapon("dagger")
	s.refused(packs(quiver, staff, dagger), "The Efficient Quiver holds 60 Arrows or Bolts")
	s.packsUp(quiver, staff, spear)
	arrows, bolts := s.ammunition("arrows", "Arrows", 40), s.ammunition("bolts", "Bolts", 20)
	more := s.ammunition("bolts", "More Bolts", 1)
	s.featureTable.act(srd521.AmmoStoreAction, arrows.String()+":"+quiver.String(), uuid.Nil)
	s.featureTable.act(srd521.AmmoStoreAction, bolts.String()+":"+quiver.String(), uuid.Nil)
	s.refused(game.ActionIntent{Kind: srd521.AmmoStoreAction, EntryID: more.String() + ":" + quiver.String()}, "holds 60 Arrows, Bolts and things like them in all")

	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, s.actor)
	s.featureTable.act(srd521.EquipmentEquip, staff.String(), uuid.Nil)
	if got := s.packed(quiver); got != "spear" {
		t.Fatal(got)
	}
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, s.actor)
	s.meets("Fang")
	s.against(5, map[string]string{"Fang": "wolf"})
	s.sturdy("Fang")
	has(t, strings.Join(s.offered(attackIntent(spear)).Options, " "), "You draw the Spear as part of this attack")
	s.featureTable.act(srd521.MartialAttack, spear.String(), s.names["Fang"], 2)
	if got := s.packed(quiver); got != "" {
		t.Fatal(got)
	}
}

// A Portable Hole is reached into only while it lies open.
func TestIntegrationPortableHole(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	hole := s.container(srd521.PortableHoleID)
	pole, rope := s.gear("pole", 1), s.gear("rope", 1)
	s.packsUp(hole, pole, rope)
	s.meets("Fang")
	s.against(60, map[string]string{"Fang": "wolf"})
	s.sturdy("Fang")
	s.refused(packs(hole, rope), "Unfold the Portable Hole first.")
	has(t, s.plays(srd521.PortableHoleID, hole, nil), "a hole 6 feet across and 10 feet deep")
	s.mustTell("The cloth lies unfolded on a solid surface")
	s.round(2)
	s.packsUp(hole, rope)
	if got := s.packed(hole); got != "rope" {
		t.Fatal(got)
	}
	s.round(2)
	has(t, s.plays(srd521.PortableHoleID+":power-fold", uuid.Nil, nil), "The hole closes over what is in it")
	s.round(2)
	s.refused(packs(hole), "Unfold the Portable Hole first.")
}

// One extradimensional space inside another ruins both, and takes everybody to the Astral
// Plane.
func TestIntegrationBagInAHole(t *testing.T) {
	s := travelTable(t, "wizard")
	bag, hole := s.container(srd521.BagOfHoldingID), s.container(srd521.PortableHoleID)
	rope, torch, kept := s.gear("rope", 1), s.gear("torch", 1), s.gear("crowbar", 1)
	s.packsUp(bag, rope)
	s.packsUp(hole, torch)
	p := s.offered(packs(hole, torch, bag))
	has(t, strings.Join(p.Options, " "), "Careful: one extradimensional space inside another tears both open.", "within 10 feet, to a random place on the Astral Plane")
	has(t, s.packsUp(hole, torch, bag), "You put the bag-of-holding into the Portable Hole.", "Both tear open and are gone with everything in them.", "Somewhere on the Astral Plane")
	if n := s.number(`SELECT count(*) FROM items WHERE id=ANY($1)`, []uuid.UUID{bag, hole, rope, torch}); n != 0 {
		t.Fatal(n, "things are left")
	}
	if n := s.number(`SELECT count(*) FROM items WHERE id=$1 AND player_character_id=$2`, kept, s.actor); n != 1 {
		t.Fatal("the crowbar is gone")
	}
	has(t, s.whereabouts("Ash"), "me at Somewhere on the Astral Plane", "Ash at Somewhere on the Astral Plane")
}

// A Bead of Nourishment is the food of a day.
func TestIntegrationBeadOfNourishment(t *testing.T) {
	f, _, _ := nutritionFixture(t, "medium")
	bead := f.magic("Bead of Nourishment", "misc", "common", boughtMagic(srd521.BeadOfNourishmentID, "standard", ""))
	f.exec(`UPDATE items SET quantity=2 WHERE id=$1`, bead)
	e := f.featureEngine()
	eat := func(quarters int) (*game.NutritionReceipt, error) {
		s, err := e.RulingScene(t.Context(), f.campaign, testUserID, f.actor)
		f.must(err)
		yes := true
		d := game.NutritionDeclaration{Actor: f.actor, Location: *s.Location, Revision: s.Nutrition.Revision, Quarters: &quarters, WholeDay: &yes, Item: &bead}
		if quarters < 4 {
			d.Discard = &yes
		}
		return e.DeclareNutritionDay(t.Context(), f.campaign, testUserID, d)
	}
	if _, err := eat(2); err == nil || !strings.Contains(err.Error(), "dissolves whole") {
		t.Fatal(err)
	}
	r, err := eat(4)
	f.must(err)
	if n := f.quantity(bead); n != 1 || !strings.HasPrefix(r.Reason, "Day 1: a Bead of Nourishment was the day's food.") || r.RationSource != nil {
		t.Fatal(n, r)
	}
	// The history stays readable.
	if s, err := e.RulingScene(t.Context(), f.campaign, testUserID, f.actor); err != nil || s.Nutrition == nil || s.Nutrition.Day != 2 {
		t.Fatal(s, err)
	}
}
