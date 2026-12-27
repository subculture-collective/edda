package srd521

import (
	"slices"
	"strings"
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

// A completed Long Rest replaces exactly one mastered weapon, and the attacks
// read what the Barbarian's own choices say, not only the two from creation.
func TestBarbarianWeaponMasteryReplacement(t *testing.T) {
	current := []string{"Greataxe", "Handaxe", "Spear"}
	f := barbarianAdvancer(t, 5)
	sheet := f.sheet()
	next, source, err := SelectMastery(sheet, current, "", "Spear>Maul", true)
	if err != nil || source != barbarianMasterySource || !slices.Equal(next, []string{"Greataxe", "Handaxe", "Maul"}) || !slices.Equal(current, []string{"Greataxe", "Handaxe", "Spear"}) {
		t.Fatalf("replace: %v %s %v", next, source, err)
	}
	for name, choice := range map[string]string{
		"not a mastered weapon": "Maul>Dagger", "already mastered": "Spear>Handaxe", "a ranged weapon": "Spear>Longbow",
		"an unknown weapon": "Spear>Lightsaber", "two at once": "Spear>Maul>Dagger",
	} {
		if _, _, err := SelectMastery(sheet, current, "", choice, true); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, _, err := SelectMastery(sheet, current[:2], "", "Greataxe>Maul", true); err == nil {
		t.Error("replaced from a list that is too short for the level")
	}
	if _, options, ok := MasteryList(sheet, BarbarianMasteryChoice, current); !ok || !strings.Contains(options[0], "Maul") || strings.Contains(options[0], "Longbow") || !strings.Contains(options[1], "Spear") {
		t.Errorf("list: %v %v", options, ok)
	}
	if _, _, ok := MasteryList(sheet, RogueMasteryChoice, current); ok {
		t.Error("a Barbarian was offered the Rogue's list")
	}

	stats := f.stats(map[string]any{"srd521_creation": map[string]any{"weapon_mastery": current[:2]}})
	for weapon, want := range map[string]string{"greataxe": MasteryCleave, "spear": MasterySap, "maul": ""} {
		if got, err := WeaponMastery(sheet, stats, weapon); err != nil || got != want {
			t.Errorf("%s: %q %v, want %q", weapon, got, err, want)
		}
	}
	// A mastery picked just before the level that gives it doesn't work yet.
	early := barbarianAdvancer(t, 3)
	if got, err := WeaponMastery(early.sheet(), early.stats(nil), "spear"); err != nil || got != "" {
		t.Errorf("next level's mastery: %q %v", got, err)
	}
}
