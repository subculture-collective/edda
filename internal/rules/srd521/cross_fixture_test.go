package srd521

import (
	"encoding/json"
	"os"
	"testing"
)

// A stored build holds one isolated entitlement. A fixture that is valid alone
// is refused once it also carries another fixture's entitlement.
func TestProjectRefusesTwoFixtureEntitlements(t *testing.T) {
	blocks := map[string]any{
		"features":  FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, ArmorClass: 14},
		"barbarian": BarbarianFixture{Profile: BarbarianFixtureProfile, Entitled: true, UnarmoredArmorClass: 14},
		"bard":      BardFixture{Profile: BardFixtureProfile, Entitled: true},
	}
	for _, fixture := range []struct {
		file, own        string
		level, hp, maxHP int
		xp               int
	}{
		{"barbarian2_features.json", "features", 2, 23, 23, 300},
		{"barbarian7_features.json", "features", 7, 68, 68, 23000},
		{"monk7_features.json", "features", 7, 52, 52, 23000},
		{"barbarian5_fast_movement.json", "barbarian", 5, 50, 50, 6500},
		{"bard5_jack_of_all_trades.json", "bard", 5, 38, 38, 6500},
	} {
		data, err := os.ReadFile("testdata/" + fixture.file)
		if err != nil {
			t.Fatal(err)
		}
		var stats map[string]map[string]any
		if err := json.Unmarshal(data, &stats); err != nil {
			t.Fatal(err)
		}
		stats["srd521"]["hit_dice"] = fixture.level
		project := func() error {
			raw, err := json.Marshal(stats)
			if err != nil {
				t.Fatal(err)
			}
			_, err = Project(raw, fixture.level, fixture.hp, fixture.maxHP, fixture.xp)
			return err
		}
		if err := project(); err != nil {
			t.Fatalf("%s alone: %v", fixture.file, err)
		}
		for key, block := range blocks {
			if key == fixture.own {
				continue
			}
			stats["srd521"][key] = block
			if err := project(); err == nil {
				t.Errorf("%s with a %s block was projected", fixture.file, key)
			}
			delete(stats["srd521"], key)
		}
	}
}
