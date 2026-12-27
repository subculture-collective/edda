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
	// Every chosen weapon's own property; an unchosen weapon gives none.
	for weapon, want := range map[string]string{"greatsword": MasteryGraze, "javelin": MasterySlow, "warhammer": "", "greataxe": "", "scimitar": ""} {
		if got, err := WeaponMastery(sheet, fighter, weapon); err != nil || got != want {
			t.Fatalf("%s mastery=%q err=%v", weapon, got, err)
		}
	}
	cleaver := withMastery(t, "testdata/fighter1.json", map[string]any{"weapon_mastery": []string{"Greataxe", "Scimitar", "Warhammer"}})
	for weapon, want := range map[string]string{"greataxe": MasteryCleave, "scimitar": MasteryNick, "warhammer": MasteryPush} {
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

// #489: Cleave's second attack rolls as the first does, but its damage leaves out
// a positive ability modifier and keeps a negative one.
func TestCleaveAttackLeavesOutThePositiveModifier(t *testing.T) {
	axe := mustWeapon(t, "greataxe")
	for strength, want := range map[int]int{16: 0, 10: 0, 8: -1} {
		b := featBuild(t, "fighter", func(b *Build) { b.Abilities["strength"] = strength })
		sheet := mustFeatSheet(t, b, 4)
		first, err := ResolveWeaponAttack(sheet, axe, 10, IncomingAttack{}, &attackDice{values: []int{14, 6}})
		if err != nil {
			t.Fatal(err)
		}
		cleave, err := ResolveCleaveAttack(sheet, axe, 10, IncomingAttack{}, &attackDice{values: []int{14, 6}})
		if err != nil {
			t.Fatal(err)
		}
		if cleave.Outcome != "hit" || cleave.Total != first.Total || cleave.DamageModifier != want || cleave.Damage != 7+want {
			t.Fatalf("Strength %d: %+v after %+v", strength, cleave, first)
		}
	}
	if _, err := ResolveCleaveAttack(nil, axe, 10, IncomingAttack{}, &attackDice{}); err == nil {
		t.Fatal("no sheet accepted")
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
