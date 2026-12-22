package srd521

import (
	"slices"
	"strings"
	"testing"
)

func TestMagicValueGuide(t *testing.T) {
	plate := variantID("plate-armor", "standard")
	for _, c := range []struct {
		identity, base string
		valueCP        int64
		value          string
	}{
		// The source's own example: 4,000 GP for Rare plus 1,500 GP of Plate.
		{variantID("armor-1-2-or-3", "plus-1"), plate, 550000, "5500 GP"},
		{variantID("potion-of-healing", "basic"), "", 5000, "50 GP"},
		{variantID("dragon-orb", "standard"), "", 0, "priceless"},
		{variantID("spell-scroll", "cantrip"), "", 3000, "30 GP, double its scribing cost of 15 GP"},
		{variantID("spell-scroll", "level-9"), "", 10_000_000, "100000 GP"},
		{variantID("ammunition-1-2-or-3", "plus-1"), variantID("ammunition", "arrows"), 0, "No guide value"},
		{variantID("bead-of-nourishment", "standard"), "", 5000, "half its rarity value"},
		{variantID("weapon-1-2-or-3", "plus-1"), variantID("longsword", "standard"), 41500, "415 GP"},
	} {
		got, err := MagicGuide(c.identity, c.base)
		if err != nil || got.ValueCP != c.valueCP || !strings.Contains(got.Value, c.value) || got.Availability != MagicAvailabilityText {
			t.Errorf("%s: %+v %v", c.identity, got, err)
		}
	}
	for _, c := range [][2]string{
		{variantID("armor-1-2-or-3", "plus-1"), ""},
		{variantID("armor-1-2-or-3", "plus-1"), variantID("longsword", "standard")},
		{variantID("armor-1-2-or-3", "plus-1"), variantID("shield", "standard")},
		{variantID("adamantine-armor", "standard"), variantID("hide-armor", "standard")},
		{variantID("potion-of-healing", "basic"), plate},
		{variantID("longsword", "standard"), ""},
		{"potion-of-healing", ""},
	} {
		if got, err := MagicGuide(c[0], c[1]); err == nil {
			t.Errorf("%v: accepted %+v", c, got)
		}
	}
}

// Every magic item must be offerable: each one that incorporates an item has
// some Equipment listing its base options admit, and no identity is also
// listed as Equipment.
func TestMagicListingsComposeWithEquipment(t *testing.T) {
	magic, err := magicListings()
	if err != nil {
		t.Fatal(err)
	}
	equipment, err := equipmentListings()
	if err != nil {
		t.Fatal(err)
	}
	bases := make([]string, 0, len(equipment))
	for id := range equipment {
		bases = append(bases, id)
	}
	slices.Sort(bases)
	for id, listing := range magic {
		if _, ok := equipment[id]; ok {
			t.Errorf("%s is both Equipment and magic", id)
		}
		base := ""
		if listing.NeedsBase() {
			i := slices.IndexFunc(bases, func(candidate string) bool {
				_, err := listing.Incorporated(candidate)
				return err == nil
			})
			if i < 0 {
				t.Errorf("%s: no Equipment satisfies %v", listing.Name, listing.baseOptions)
				continue
			}
			base = bases[i]
		}
		if _, err := MagicGuide(id, base); err != nil {
			t.Errorf("%s: %v", listing.Name, err)
		}
		// Each base option names something that exists.
		for _, option := range listing.baseOptions {
			if !slices.ContainsFunc(bases, func(candidate string) bool {
				return baseAllows(option, rowSlug(candidate), equipment[candidate])
			}) {
				t.Errorf("%s: base option %q admits nothing", listing.Name, option)
			}
		}
	}
	if len(magic) < 250 {
		t.Fatalf("only %d magic variants indexed", len(magic))
	}
}
