package srd521

import (
	"encoding/json"
	"strings"
	"testing"
)

// The magic containers hold what their catalogue records say.
func TestMagicContainersMatchTheCatalogue(t *testing.T) {
	records := catalogue(t)
	details := func(id, key string, into any) {
		t.Helper()
		if err := json.Unmarshal(records[id].Details[key], into); err != nil {
			t.Fatal(id, err)
		}
	}
	of := func(id string) Container {
		t.Helper()
		c, ok := ContainerOf(EquipmentIdentityForSlug(id))
		m, magic := ReadMagicItem([]byte(`{"srd521_item":"` + EquipmentIdentityForSlug(id) + `"}`))
		if gives := m.Gives(); !ok || !c.Packs() || !c.Space || !magic || !m.Playable() || gives == "" || strings.Contains(gives, "%!") {
			t.Fatal(id, ok, c, gives)
		}
		if r := records[id]; r.Attunement.Mode != "none" || Attunable(id) || r.Equip.Mode != "none" {
			t.Fatal(id, r)
		}
		return c
	}
	var bag struct {
		CapacityPounds    int64 `json:"capacity_pounds"`
		CapacityCubicFeet int64 `json:"capacity_cubic_feet"`
		WeightPounds      int64 `json:"weight_pounds"`
		GateRadiusFeet    int   `json:"gate_radius_feet"`
	}
	details(BagOfHoldingID, "holding", &bag)
	if c := of(BagOfHoldingID); c.Pounds != bag.CapacityPounds || c.Volume != bag.CapacityCubicFeet*1000 || c.Weighs != bag.WeightPounds || !c.Rift || RiftFeet != bag.GateRadiusFeet {
		t.Error(c, bag)
	}
	type pouch struct {
		Count             int
		CapacityPounds    int64 `json:"capacity_pounds"`
		CapacityCubicFeet int64 `json:"capacity_cubic_feet"`
	}
	var sack struct {
		WeightPounds int64 `json:"weight_pounds"`
		Side         pouch `json:"side_pouches"`
		Middle       pouch `json:"central_pouch"`
	}
	details(HandyHaversackID, "handy_haversack", &sack)
	var pockets []pocket
	for _, p := range []pouch{sack.Side, sack.Middle} {
		for range p.Count {
			pockets = append(pockets, pocket{p.CapacityPounds, p.CapacityCubicFeet * 1000})
		}
	}
	c := of(HandyHaversackID)
	if len(c.pockets) != len(pockets) || c.pockets[0] != pockets[0] || c.pockets[1] != pockets[1] || c.pockets[2] != pockets[2] || c.Weighs != sack.WeightPounds || !c.Rift || !c.AtHand {
		t.Error(c, pockets)
	}
	var hole struct {
		DiameterFeet float64 `json:"diameter_feet"`
		Unfold       struct {
			DepthFeet float64 `json:"depth_feet"`
		}
	}
	details(PortableHoleID, "portable_hole", &hole)
	if c := of(PortableHoleID); c.Volume/1000 != int64(3.14159*hole.DiameterFeet*hole.DiameterFeet/4*hole.Unfold.DepthFeet) || c.Weighs != 0 || !c.Rift || !c.Long || !c.Unfolds {
		t.Error(c, hole)
	}
	var quiver struct {
		Compartments []struct{ Capacity int }
		Most         int64 `json:"max_weight_pounds"`
	}
	details(EfficientQuiverID, "quiver", &quiver)
	if c := of(EfficientQuiverID); len(quiver.Compartments) != 3 || quiverShots != quiver.Compartments[0].Capacity || c.shafts != quiver.Compartments[1].Capacity || c.longs != quiver.Compartments[2].Capacity || c.Weighs != quiver.Most || c.Rift || !c.Draws() {
		t.Error(c, quiver)
	}
}

func TestMagicContainersHold(t *testing.T) {
	thing := func(pounds, feet int64) BackpackContentMeasure {
		return BackpackContentMeasure{Weight: WholePounds(pounds), VolumeMilliCuFt: feet * 1000, Identity: EquipmentIdentityForSlug("chest"), Quantity: 1}
	}
	gear := func(slug string, n int) BackpackContentMeasure {
		return BackpackContentMeasure{Weight: WholePounds(1), VolumeMilliCuFt: 1, Identity: EquipmentIdentityForSlug(slug), Quantity: n}
	}
	for _, tc := range []struct {
		slug  string
		items []BackpackContentMeasure
		fits  bool
	}{
		{BagOfHoldingID, []BackpackContentMeasure{thing(500, 64)}, true},
		{BagOfHoldingID, []BackpackContentMeasure{thing(501, 1)}, false},
		{BagOfHoldingID, []BackpackContentMeasure{thing(1, 65)}, false},
		// The big ones need the middle, and the rest go to the sides.
		{HandyHaversackID, []BackpackContentMeasure{thing(200, 25), thing(500, 64), thing(200, 25)}, true},
		{HandyHaversackID, []BackpackContentMeasure{thing(1, 26), thing(1, 26), thing(1, 26)}, false},
		{HandyHaversackID, []BackpackContentMeasure{thing(201, 1), thing(300, 1)}, false},
		{HandyHaversackID, []BackpackContentMeasure{thing(201, 1), thing(299, 1), thing(200, 1), thing(200, 1)}, true},
		{PortableHoleID, []BackpackContentMeasure{thing(5000, 282)}, true},
		{PortableHoleID, []BackpackContentMeasure{thing(1, 283)}, false},
		{EfficientQuiverID, []BackpackContentMeasure{gear("javelin", 18), gear("longbow", 1), gear("quarterstaff", 2), gear("spear", 3)}, true},
		{EfficientQuiverID, []BackpackContentMeasure{gear("javelin", 24)}, true},
		{EfficientQuiverID, []BackpackContentMeasure{gear("javelin", 25)}, false},
		{EfficientQuiverID, []BackpackContentMeasure{gear("spear", 7)}, false},
		{EfficientQuiverID, []BackpackContentMeasure{gear("dagger", 1)}, false},
	} {
		c, _ := ContainerOf(EquipmentIdentityForSlug(tc.slug))
		if _, _, err := c.Holds(tc.items); (err == nil) != tc.fits {
			t.Errorf("%s with %v: %v", tc.slug, tc.items, err)
		}
	}
	quiver := EquipmentIdentityForSlug(EfficientQuiverID)
	if !MixesAmmunition(quiver) || AmmunitionCapacity(quiver, "arrows") != 60 || AmmunitionCapacity(quiver, "bolts") != 60 || AmmunitionCapacity(quiver, "bullets-sling") != 0 {
		t.Error("the quiver's Arrows and Bolts")
	}
	for id, want := range map[string]bool{BagOfHoldingID: true, HandyHaversackID: true, PortableHoleID: true, LifeTrappingID: true, EfficientQuiverID: false, "backpack": false} {
		if TearsOpen(EquipmentIdentityForSlug(id)) != want {
			t.Error(id, "tears open:", !want)
		}
	}
	for props, want := range map[string]string{
		`{"srd521_item":"` + itemIdentityPrefix + `weapon-1-2-or-3/variant/plus-1","srd521_base":"` + itemIdentityPrefix + `longsword/variant/standard"}`: "longsword",
		`{"srd521_item":"` + itemIdentityPrefix + `staff-of-fire/variant/standard"}`:                                                                      "quarterstaff",
		`{"srd521_item":"` + itemIdentityPrefix + `ring-of-jumping/variant/standard"}`:                                                                    "ring-of-jumping",
	} {
		if as, ok := PackedAs([]byte(props)); !ok || as != EquipmentIdentityForSlug(want) {
			t.Error(props, as, ok)
		}
	}
}
