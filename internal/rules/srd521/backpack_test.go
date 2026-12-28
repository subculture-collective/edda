package srd521

import (
	"strings"
	"testing"
)

func TestBackpackExactDualCapacity(t *testing.T) {
	listing, err := EquipmentListingFor(BackpackIdentity)
	if err != nil || listing.Name != "Backpack" {
		t.Fatal(listing, err)
	}
	backpack, _ := ContainerOf(BackpackIdentity)
	got, vol, err := backpack.Holds([]BackpackContentMeasure{{Weight: WholePounds(20), VolumeMilliCuFt: 500}, {Weight: WholePounds(10), VolumeMilliCuFt: 500}})
	if err != nil || got != WholePounds(30) || vol != 1000 {
		t.Fatal(got, vol, err)
	}
	for _, v := range []struct {
		items []BackpackContentMeasure
		want  string
	}{
		{[]BackpackContentMeasure{{Weight: WholePounds(31), VolumeMilliCuFt: 1000}}, "30 lb"},
		{[]BackpackContentMeasure{{Weight: WholePounds(1), VolumeMilliCuFt: 1100}}, "1 cubic foot"},
		{[]BackpackContentMeasure{{VolumeMilliCuFt: 1}}, "Unknown"},
		{[]BackpackContentMeasure{{Weight: WholePounds(1), VolumeMilliCuFt: 0}}, "Unknown"},
	} {
		if _, _, err := backpack.Holds(v.items); err == nil || !strings.Contains(err.Error(), v.want) {
			t.Fatal(v, err)
		}
	}
}

func TestContainers(t *testing.T) {
	of := func(slug string) Container {
		t.Helper()
		c, ok := ContainerOf(EquipmentIdentityForSlug(slug))
		if !ok {
			t.Fatal(slug, "is no container")
		}
		if _, err := EquipmentListingFor(EquipmentIdentityForSlug(slug)); err != nil {
			t.Fatal(slug, err)
		}
		return c
	}
	for _, c := range containers {
		of(c.Slug)
	}
	limits := map[string]string{
		"backpack": "30 lb. and 1 cubic foot", "barrel": "4 cubic feet", "basket": "40 lb. and 2 cubic feet", "bucket": "half a cubic foot",
		"case-map-or-scroll": "10 sheets of paper or 5 of parchment", "chest": "12 cubic feet", "pouch": "6 lb. and 1/5 cubic foot", "sack": "30 lb. and 1 cubic foot",
	}
	for slug, want := range limits {
		if c := of(slug); !c.Packs() || c.Limits() != want {
			t.Errorf("%s holds %q", slug, c.Limits())
		}
	}
	liquids := map[string]string{
		"barrel": "40 gallons", "bottle-glass": "1 1/2 pints", "bucket": "half a cubic foot", "flask": "1 pint", "jug": "1 gallon", "pot-iron": "1 gallon", "vial": "4 ounces", "waterskin": "4 pints",
	}
	for slug, want := range liquids {
		if got := LiquidText(of(slug).Ounces); got != want {
			t.Errorf("%s holds %s, want %s", slug, got, want)
		}
		if _, ok := GearActionOf(slug, "fill"); !ok {
			t.Errorf("%s can't be filled", slug)
		}
	}

	// A case holds 10 sheets of paper, 5 of parchment, or some of both.
	sheets := func(slug string, quantity int) BackpackContentMeasure {
		return BackpackContentMeasure{Weight: WholePounds(0), VolumeMilliCuFt: 1, Sheets: CaseSheets(EquipmentIdentityForSlug(slug), quantity)}
	}
	scrolls := of("case-map-or-scroll")
	for _, fits := range [][]BackpackContentMeasure{{sheets("paper", 10)}, {sheets("parchment", 5)}, {sheets("paper", 4), sheets("map", 1), sheets("parchment", 2)}} {
		if _, _, err := scrolls.Holds(fits); err != nil {
			t.Error(fits, err)
		}
	}
	for _, over := range [][]BackpackContentMeasure{{sheets("paper", 11)}, {sheets("parchment", 6)}, {sheets("paper", 9), sheets("parchment", 1)}, {sheets("torch", 1)}} {
		if _, _, err := scrolls.Holds(over); err == nil {
			t.Error(over, "fits in a case")
		}
	}

	// Gear that nobody measured takes 1 cubic foot for every 30 pounds, and a hard vessel
	// at least the room it holds.
	rough := func(slug string, pounds int64, quantity int) int64 {
		return RoughVolume(EquipmentIdentityForSlug(slug), WholePounds(pounds), quantity)
	}
	if a, b, c, d, e := rough("torch", 30, 30), rough("paper", 0, 20), rough("chest", 25, 1), rough("sack", 1, 1), rough("rope", 5, 1); a != 1000 || b != 20 || c != 12000 || d != 34 || e != 167 {
		t.Errorf("rough volumes: %d %d %d %d %d", a, b, c, d, e)
	}
	for slug, long := range map[string]bool{"ladder": true, "pole": true, "greatsword": true, "halberd": true, "dagger": false, "rope": false} {
		if TooLong(EquipmentIdentityForSlug(slug)) != long {
			t.Errorf("%s too long: %v", slug, !long)
		}
	}
}
