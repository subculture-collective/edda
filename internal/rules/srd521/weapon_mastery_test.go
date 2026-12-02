package srd521

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// withMastery adds creation's Weapon Mastery record to a build's stats.
func withMastery(t *testing.T, path string, record any) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var stats map[string]any
	if err := json.Unmarshal(data, &stats); err != nil {
		t.Fatal(err)
	}
	if record != nil {
		stats["srd521_creation"] = record
	}
	data, err = json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestWeaponMasteryRequiresWeaponFeatureAndChoice(t *testing.T) {
	chosen := map[string]any{"weapon_mastery": []string{"Longsword", "Greatsword", "Javelin"}}
	fighter := withMastery(t, "testdata/fighter1.json", chosen)
	sheet, err := Project(fighter, 1, 12, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := WeaponMastery(sheet, fighter, "longsword"); err != nil || got != MasterySap {
		t.Fatalf("longsword mastery=%q err=%v", got, err)
	}
	// Every chosen weapon's own property; an unchosen weapon or a property
	// Edda does not play (Nick) gives none.
	for weapon, want := range map[string]string{"greatsword": MasteryGraze, "javelin": MasterySlow, "warhammer": "", "greataxe": "", "scimitar": ""} {
		if got, err := WeaponMastery(sheet, fighter, weapon); err != nil || got != want {
			t.Fatalf("%s mastery=%q err=%v", weapon, got, err)
		}
	}
	cleaver := withMastery(t, "testdata/fighter1.json", map[string]any{"weapon_mastery": []string{"Greataxe", "Scimitar", "Warhammer"}})
	for weapon, want := range map[string]string{"greataxe": MasteryCleave, "scimitar": "", "warhammer": MasteryPush} {
		if got, err := WeaponMastery(sheet, cleaver, weapon); err != nil || got != want {
			t.Fatalf("%s mastery=%q err=%v", weapon, got, err)
		}
	}
	for name, stats := range map[string][]byte{
		"no record":            withMastery(t, "testdata/fighter1.json", nil),
		"longsword not chosen": withMastery(t, "testdata/fighter1.json", map[string]any{"weapon_mastery": []string{"Greatsword", "Javelin", "Flail"}}),
	} {
		if got, err := WeaponMastery(sheet, stats, "longsword"); err != nil || got != "" {
			t.Fatalf("%s: mastery=%q err=%v", name, got, err)
		}
	}
	if _, err := WeaponMastery(sheet, withMastery(t, "testdata/fighter1.json", map[string]any{"weapon_mastery": "Longsword"}), "longsword"); err == nil {
		t.Fatal("malformed choice accepted")
	}
	// A recorded choice without the Weapon Mastery feature grants nothing.
	cleric := withMastery(t, "testdata/cleric1.json", chosen)
	clericSheet, err := Project(cleric, 1, 1, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := WeaponMastery(clericSheet, cleric, "longsword"); got != "" {
		t.Fatalf("cleric got %q", got)
	}
}

func TestApplySapOnlyOnAnEncounterHit(t *testing.T) {
	for _, tc := range []struct {
		outcome     string
		inEncounter bool
		applied     bool
	}{
		{"hit", true, true},
		{"critical-hit", true, true},
		{"miss", true, false},
		{"hit", false, false},
	} {
		r := &AttackReceipt{Weapon: "Longsword (one hand)", Target: "Bandit", Outcome: tc.outcome}
		ApplySap(r, tc.inEncounter)
		if r.Mastery == nil || r.Mastery.Property != MasterySap || r.Mastery.Applied != tc.applied || r.Mastery.Effect == "" || !slices.Contains(r.SourceIDs, SapSource) {
			t.Fatalf("%+v: %+v", tc, r.Mastery)
		}
	}
}
