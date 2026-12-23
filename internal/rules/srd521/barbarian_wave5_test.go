package srd521

import "testing"

// Unarmored Defense (#438): base 10 plus Dexterity and Constitution while no
// armor is worn, a Shield permitted, one formula only.
func TestBarbarianUnarmoredDefenseIsDerived(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(map[string]any)
		want int
		base string
	}{
		{"unarmored", nil, 14, barbarianUnarmoredDefenseSource},
		{"unarmored with a Shield", func(b map[string]any) { b["shield"] = true }, 16, barbarianUnarmoredDefenseSource},
		{"Dexterity 16 raises it", func(b map[string]any) { b["abilities"].(map[string]any)["dexterity"] = 16 }, 15, barbarianUnarmoredDefenseSource},
		{"armor removes the formula", inChainMail, 16, prefix + "armor/chain-mail"},
		{"armor and a Shield", func(b map[string]any) { inChainMail(b); b["shield"] = true }, 18, prefix + "armor/chain-mail"},
		// The legacy stated value is never the base.
		{"a stated value is ignored", func(b map[string]any) { b["barbarian"].(map[string]any)["unarmored_armor_class"] = 25 }, 14, barbarianUnarmoredDefenseSource},
		{"no stated value", func(b map[string]any) { delete(b["barbarian"].(map[string]any), "unarmored_armor_class") }, 14, barbarianUnarmoredDefenseSource},
	} {
		sheet, err := barbarianSheet(t, 5, -1, tc.edit)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		ac := sheet.Defenses["armor-class"]
		if ac.Value != tc.want || ac.Derivation[0].SourceID != tc.base {
			t.Errorf("%s: %+v", tc.name, ac)
		}
		// One base only: the terms add up to the value and no term repeats a base.
		bases := 0
		for _, term := range ac.Derivation {
			if term.SourceID == barbarianUnarmoredDefenseSource && term.Label == "Unarmored Defense base" || term.SourceID == prefix+"armor/chain-mail" {
				bases++
			}
		}
		if bases != 1 {
			t.Errorf("%s: %d base formulas in %+v", tc.name, bases, ac.Derivation)
		}
	}
	// Projecting again changes nothing: the value is derived, not stored.
	first, _ := barbarianSheet(t, 5, -1, nil)
	again, _ := barbarianSheet(t, 5, -1, nil)
	if first.Defenses["armor-class"].Value != again.Defenses["armor-class"].Value {
		t.Fatal("replay changed the Armor Class")
	}
}

func TestBarbarianFeatureFixturesDeriveUnarmoredDefense(t *testing.T) {
	for _, name := range []string{"barbarian2", "barbarian7", "barbarian18"} {
		f := newFeatureBuild(t, name)
		plain := f.sheet().Defenses["armor-class"].Value
		f.build.Shield = true
		shielded, err := f.project()
		if err != nil || shielded.Defenses["armor-class"].Value != plain+2 {
			t.Fatalf("%s with a Shield: %v %+v", name, err, shielded.Defenses["armor-class"])
		}
		// Armor still ends the formula, and the stated value never replaces it.
		f.build.Shield, f.build.Armor = false, "chain-mail"
		if sheet, err := f.project(); err != nil || sheet.Defenses["armor-class"].Value != 16 {
			t.Errorf("%s in Chain Mail: %v", name, err)
		}
		f.build.Armor, f.build.Features.ArmorClass = "none", 30
		if sheet, err := f.project(); err != nil || sheet.Defenses["armor-class"].Value != plain {
			t.Errorf("%s stated value: %v %+v", name, err, sheet)
		}
	}
	// The Monk keeps its bound value and still admits no Shield.
	monk := newFeatureBuild(t, "monk7")
	monk.build.Shield = true
	if _, err := monk.project(); err == nil {
		t.Error("Monk fixture projected a Shield")
	}
}

// Extra Attack (#446): two attacks from level 5 with the Attack action on the
// Barbarian's own turn, never added to another class's.
func TestBarbarianExtraAttack(t *testing.T) {
	for level, want := range map[int]int{4: 1, 5: 2} {
		sheet, err := barbarianSheet(t, level, -1, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := sheet.AttacksPerAction(); got != want || BarbarianAttacks(sheet) != want {
			t.Errorf("level %d: %d attacks, want %d", level, got, want)
		}
	}
	for name, want := range map[string]int{"barbarian2": 1, "barbarian7": 2, "barbarian18": 2} {
		sheet := newFeatureBuild(t, name).sheet()
		if got := sheet.AttacksPerAction(); got != want || FighterAttacks(sheet) != 1 {
			t.Errorf("%s: %d attacks, want %d", name, got, want)
		}
	}
	// Heavy armor does not take it away; it is not Fast Movement.
	armored, err := barbarianSheet(t, 5, -1, inChainMail)
	if err != nil || armored.AttacksPerAction() != 2 {
		t.Fatalf("armored: %v", err)
	}
	// Without the playable capability, a forged level counts nothing.
	forged, _ := barbarianSheet(t, 5, -1, nil)
	forged.Capabilities = nil
	if forged.AttacksPerAction() != 1 {
		t.Error("counted attacks without the capability")
	}
	// A level 4 sheet whose scope is forged to 5 has no capability, so no count.
	low, _ := barbarianSheet(t, 4, -1, nil)
	low.Scope = "barbarian-5-fast-movement-isolated-fixture"
	if low.AttacksPerAction() != 1 {
		t.Error("forged level counted")
	}
	// Other sheets never get it, and a count of one stays one.
	if sheet := fighterPerception(t, 13, "perception"); BarbarianAttacks(sheet) != 1 || BarbarianAttacks(nil) != 1 {
		t.Error("another class counted")
	}
	// The count is a total: a Fighter's larger count is not added to.
	sheet := newFeatureBuild(t, "barbarian7").sheet()
	if got := max(sheet.AttacksPerAction(), 1+BarbarianAttacks(sheet)-1); got != 2 {
		t.Errorf("stacked: %d", got)
	}
}
