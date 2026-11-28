package srd521

import "testing"

func TestVesselDamageThreshold(t *testing.T) {
	row := func(slug string) VesselRow {
		r, ok := VesselRowNamed(slug)
		if !ok {
			t.Fatal(slug)
		}
		return r
	}
	for _, c := range []struct {
		slug               string
		hp, amount, wantHP int
	}{
		{"sailing-ship", 300, 14, 300}, {"sailing-ship", 300, 15, 285}, {"sailing-ship", 285, 10, 285},
		{"keelboat", 100, 9, 100}, {"keelboat", 100, 11, 89},
		{"rowboat", 50, 1, 49}, {"airship", 300, 1, 299},
		{"rowboat", 3, 40, 0}, {"sailing-ship", 0, 20, 0},
	} {
		got, err := ApplyVesselDamage(row(c.slug), c.hp, VesselDamage{Amount: c.amount, Type: "slashing"})
		if err != nil || got.After != c.wantHP {
			t.Errorf("%s %d HP, %d damage: %+v %v, want %d", c.slug, c.hp, c.amount, got, err, c.wantHP)
		}
	}
	ship := row("sailing-ship")
	for _, bad := range []VesselDamage{
		{Amount: 20, Type: "poison"}, {Amount: 20, Type: "psychic"}, {Amount: 20, Type: "fire", Ruling: VesselDamageAffects},
		{Amount: 0, Type: "fire"}, {Amount: -1, Type: "fire"}, {Amount: 20, Type: "sonic"},
	} {
		if _, err := ApplyVesselDamage(ship, 300, bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	// A ruling that the damage affects the vessel still meets the threshold.
	if got, err := ApplyVesselDamage(ship, 300, VesselDamage{Amount: 14, Type: "poison", Ruling: VesselDamageAffects}); err != nil || got.Taken != 0 {
		t.Errorf("ruled poison below the threshold: %+v %v", got, err)
	}
	if _, err := ApplyVesselDamage(ship, 301, VesselDamage{Amount: 20, Type: "fire"}); err == nil {
		t.Error("accepted Hit Points above the table maximum")
	}
	for _, vessel := range []string{"airship", "galley", "keelboat", "longship", "rowboat", "sailing-ship", "warship"} {
		if row(vessel).HitPoints > MaxRepairHitPoints {
			t.Errorf("%s exceeds MaxRepairHitPoints", vessel)
		}
	}
}

func TestShipRepairCost(t *testing.T) {
	for _, c := range []struct {
		hp, missing int
		abundant    bool
		priceCP     int64
		seconds     int
		days        string
	}{
		{15, 15, false, 30000, 15 * 86400, "15 days"},
		{15, 15, true, 15000, 648000, "7 1/2 days"},
		{1, 15, true, 1000, 43200, "half a day"},
		{1, 1, false, 2000, 86400, "1 day"},
		{2, 2, true, 2000, 86400, "1 day"},
	} {
		price, seconds, err := ShipRepairCost(c.hp, c.missing, c.abundant)
		if err != nil || price != c.priceCP || seconds != c.seconds || FormatDays(seconds) != c.days {
			t.Errorf("%+v: %d CP, %d s (%s) %v", c, price, seconds, FormatDays(seconds), err)
		}
	}
	for _, c := range [][2]int{{16, 15}, {0, 15}, {-1, 15}, {1, 0}} {
		if _, _, err := ShipRepairCost(c[0], c[1], false); err == nil {
			t.Errorf("repairing %d of %d missing was accepted", c[0], c[1])
		}
	}
}
