package srd521

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Containers whose room lies in a space of its own (SRD 5.2.1 "Magic Items A-Z": Bag of
// Holding, Efficient Quiver, Handy Haversack, Portable Hole; adapted, see Attribution). They
// hold things like the ordinary containers in backpack.go and weigh the same however full
// they are.
const (
	BagOfHoldingID    = "bag-of-holding"
	HandyHaversackID  = "handy-haversack"
	PortableHoleID    = "portable-hole"
	EfficientQuiverID = "efficient-quiver"
	LifeTrappingID    = "mirror-of-life-trapping"

	// RiftFeet is how far the gate reaches that opens when one such space goes into another.
	RiftFeet = 10
)

// pocket is one part of a container with room of its own.
type pocket struct {
	pounds, volume int64
}

var magicContainers = []Container{
	{Slug: BagOfHoldingID, Name: "Bag of Holding", Pounds: 500, Volume: 64000, Soft: true, Space: true, Weighs: 5, Rift: true},
	{Slug: HandyHaversackID, Name: "Handy Haversack", Volume: 114000, Soft: true, Space: true, Weighs: 5, Rift: true, AtHand: true,
		pockets: []pocket{{200, 25000}, {200, 25000}, {500, 64000}}},
	// Six feet across and 10 feet deep.
	{Slug: PortableHoleID, Name: "Portable Hole", Volume: 282000, Soft: true, Space: true, Rift: true, Long: true, Unfolds: true},
	{Slug: EfficientQuiverID, Name: "Efficient Quiver", Soft: true, Space: true, Weighs: 2, Long: true, shafts: 18, longs: 6},
}

// tearsText is what every such space does inside another one.
const tearsText = "putting it into another extradimensional space destroys both with everything in them, and opens a gate that draws every creature within 10 feet to a random place on the Astral Plane"

// containerItems is what the storyteller and the owner read about a magic container that has
// no use of its own but to hold things.
var containerItems = map[string]carriedMagic{
	BagOfHoldingID:    {gives: "it holds up to 500 pounds and 64 cubic feet and always weighs 5 pounds; taking something out of it takes a Utilize action; a creature inside has air for 10 minutes, divided by the number of creatures; if the bag is overloaded, pierced or torn, it is destroyed and what is in it is scattered across the Astral Plane, and turned inside out it drops everything unharmed; " + tearsText},
	HandyHaversackID:  {gives: "each of its two side pouches holds up to 200 pounds and 25 cubic feet, the middle one 500 pounds and 64 cubic feet, and it always weighs 5 pounds; whatever its owner reaches for lies on top and comes out with a Bonus Action or a Utilize action; a creature inside has air for 10 minutes, divided by the number of creatures; if it is overloaded, pierced or torn, it is destroyed and what is in it is lost for good; " + tearsText},
	EfficientQuiverID: {gives: "it holds up to 60 Arrows or Bolts, 18 Javelins and 6 long things such as bows, Quarterstaffs and Spears, and never weighs more than 2 pounds; anything in it is drawn like an arrow from a quiver or a sword from its scabbard"},
}

// holeItems is the Portable Hole, and holePowers its unfolding.
var holeItems = map[string]spellItem{
	PortableHoleID: carried("it holds whatever fits into a hole 6 feet across and 10 feet deep, about 282 cubic feet, and weighs next to nothing; you can take a Magic action to unfold it on or against a solid surface, and another to fold it up with everything in it; a creature inside has air for 1 hour, divided by the number of creatures, and can take an action to get out of the folded hole with a successful DC 10 Strength (Athletics) check; "+tearsText, itemSpell{id: PortableHoleID}),
}

var holePowers = map[string]toldItem{
	PortableHoleID: wonder("Unfold the hole", StorySpell{Open: true, Here: true, Once: true,
		Effect: "The cloth lies unfolded on a solid surface and is a hole 6 feet across and 10 feet deep, in a space of its own: it makes no opening to what lies behind the surface. A creature in it climbs out over the edge. Somebody can take a Magic action to take hold of the edges of the cloth and fold it up, with whatever is in the hole."},
		toldUse{ID: "power-fold", Label: "Fold the hole up (Magic action)", Quiet: true, Takes: ActionMagic, Ends: true, Does: "The hole closes over what is in it, and you hold a cloth again."}),
}

// Draws reports a container whose things are drawn like a sword from its scabbard.
func (c Container) Draws() bool { return c.longs > 0 }

// TearsOpen reports an item that ruins itself and any space it is put into: a Bag of
// Holding, a Handy Haversack, a Portable Hole or a Mirror of Life Trapping.
func TearsOpen(identity string) bool {
	c, ok := ContainerOf(identity)
	return ok && c.Rift || identity == EquipmentIdentityForSlug(LifeTrappingID)
}

// PackedAs is the listing that says how heavy and how long a magic item is: that of the
// weapon or the armor it is, a Quarterstaff's for a staff, or its own. ok is false for a
// record that isn't one.
func PackedAs(properties []byte) (identity string, ok bool) {
	m, ok := ReadMagicItem(properties)
	switch {
	case !ok:
		return "", false
	case m.Base != "":
		return EquipmentIdentityForSlug(m.Base), true
	case spellItems[m.castID()].staff:
		return EquipmentIdentityForSlug(focusStaff), true
	}
	return m.Listing.Identity, true
}

// inPockets fits each record whole into the first pocket with room for it, the largest
// records first and the smallest pockets first.
func (c Container) inPockets(items []BackpackContentMeasure) error {
	type load struct {
		weight Pounds
		volume int64
	}
	in := make([]load, len(c.pockets))
	for i := range in {
		in[i].weight = WholePounds(0)
	}
	sorted := slices.Clone(items)
	slices.SortStableFunc(sorted, func(a, b BackpackContentMeasure) int {
		return cmp.Or(cmp.Compare(b.VolumeMilliCuFt, a.VolumeMilliCuFt), cmp.Compare(b.Weight.Numerator*a.Weight.Denominator, a.Weight.Numerator*b.Weight.Denominator))
	})
records:
	for _, item := range sorted {
		for i, p := range c.pockets {
			full := load{in[i].weight.Add(item.Weight), in[i].volume + item.VolumeMilliCuFt}
			if !full.weight.Over(p.pounds) && full.volume <= p.volume {
				in[i] = full
				continue records
			}
		}
		return fmt.Errorf("That doesn't fit in the %s: it holds %s.", c.Name, c.Limits())
	}
	return nil
}

// javelins are what the middle part of an Efficient Quiver holds: Javelins and things like
// them.
var javelins = []string{"javelin", "trident"}

// longThings are what its longest part holds besides whatever is too long for an ordinary
// container: bows.
var longThings = []string{"longbow", "shortbow"}

// inQuiver counts what lies in the two long parts of an Efficient Quiver.
func (c Container) inQuiver(items []BackpackContentMeasure) error {
	shafts, longs := 0, 0
	for _, item := range items {
		slug := packSlug(item.Identity)
		switch {
		case slices.Contains(javelins, slug):
			shafts += item.Quantity
		case TooLong(item.Identity) || slices.Contains(longThings, slug):
			longs += item.Quantity
		default:
			return fmt.Errorf("The %s holds %s.", c.Name, c.Limits())
		}
	}
	// A Javelin is a long thing too.
	if longs+max(shafts-c.shafts, 0) > c.longs {
		return fmt.Errorf("The %s holds %s.", c.Name, c.Limits())
	}
	return nil
}

func packSlug(identity string) string {
	return strings.TrimSuffix(strings.TrimPrefix(identity, itemIdentityPrefix), "/variant/standard")
}
