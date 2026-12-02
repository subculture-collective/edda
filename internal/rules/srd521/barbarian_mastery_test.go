package srd521

import (
	"slices"
	"testing"
)

// #439: a Barbarian masters 2 kinds of Simple or Martial melee weapon, 3 from
// level 4 and 4 from level 10, counted from the class row. Ranged-only weapons,
// repeats and a wrong count are refused, and the choices grant nothing else.
func TestBarbarianWeaponMasteryChoices(t *testing.T) {
	for level, want := range map[int]int{1: 2, 2: 2, 3: 2, 4: 3, 9: 3, 10: 4, 20: 4} {
		if got := BarbarianMasteryKinds(level); got != want {
			t.Errorf("level %d: %d", level, got)
		}
	}
	two, three, four := []string{"Greataxe", "Handaxe"}, []string{"Greataxe", "Handaxe", "Spear"}, []string{"Greataxe", "Handaxe", "Spear", "Maul"}
	for level, choices := range map[int][]string{1: two, 3: two, 4: three, 9: three, 10: four, 20: four} {
		if err := ValidateBarbarianMastery(level, choices); err != nil {
			t.Errorf("level %d %v: %v", level, choices, err)
		}
	}
	for name, tc := range map[string]struct {
		level   int
		choices []string
	}{
		"too many for the row": {3, three},
		"too few for the row":  {4, two},
		"a fifth at level 10":  {10, append(slices.Clone(four), "Dagger")},
		"a repeat":             {1, []string{"Greataxe", "Greataxe"}},
		"a ranged-only weapon": {1, []string{"Greataxe", "Longbow"}},
		"a ranged Simple one":  {1, []string{"Greataxe", "Shortbow"}},
		"an unknown weapon":    {1, []string{"Greataxe", "Lightsaber"}},
		"no choices":           {1, nil},
		"level 0":              {0, two},
		"level 21":             {21, four},
	} {
		if err := ValidateBarbarianMastery(tc.level, tc.choices); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// A completed Long Rest allows replacing exactly one choice.
func TestBarbarianWeaponMasteryReplacement(t *testing.T) {
	current := []string{"Greataxe", "Handaxe", "Spear"}
	next, err := ReplaceBarbarianMastery(4, current, "Spear", "Maul", true)
	if err != nil || !slices.Equal(next, []string{"Greataxe", "Handaxe", "Maul"}) || !slices.Equal(current, []string{"Greataxe", "Handaxe", "Spear"}) {
		t.Fatalf("replace: %v %v", next, err)
	}
	for name, tc := range map[string]struct {
		drop, add string
		finished  bool
	}{
		"no finished rest":      {"Spear", "Maul", false},
		"not a mastered weapon": {"Maul", "Dagger", true},
		"already mastered":      {"Spear", "Handaxe", true},
		"a ranged weapon":       {"Spear", "Longbow", true},
		"an unknown weapon":     {"Spear", "Lightsaber", true},
	} {
		if _, err := ReplaceBarbarianMastery(4, current, tc.drop, tc.add, tc.finished); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// A saved list that no longer fits its row can't be replaced from.
	if _, err := ReplaceBarbarianMastery(3, current, "Spear", "Maul", true); err == nil {
		t.Error("replaced from a list that is too long for the row")
	}
}
