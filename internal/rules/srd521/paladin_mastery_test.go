package srd521

import (
	"slices"
	"testing"
)

func TestPaladinMasteryUsesOwnClassAndSharedProperties(t *testing.T) {
	sheet := &CharacterSheet{Scope: "paladin-1-features-isolated-fixture"}
	kinds, source, err := SelectMastery(sheet, nil, PaladinMasteryChoice, "Longsword>Javelin", false)
	if err != nil || source != PaladinMasterySource || !slices.Equal(kinds, []string{"Longsword", "Javelin"}) {
		t.Fatalf("Paladin selection %v %s: %v", kinds, source, err)
	}
	next, source, err := SelectMastery(sheet, kinds, "", "Javelin>Halberd", true)
	if err != nil || source != PaladinMasterySource || !slices.Equal(next, []string{"Longsword", "Halberd"}) || kinds[1] != "Javelin" {
		t.Fatalf("Paladin replacement %v %s: %v", next, source, err)
	}
	for _, scope := range []string{"paladin-0-features-isolated-fixture", "paladin-21-features-isolated-fixture", "fighter-5-features-isolated-fixture", "ranger-20-features-isolated-fixture", "paladin-5-multiclass"} {
		if _, _, err := SelectMastery(&CharacterSheet{Scope: scope}, nil, PaladinMasteryChoice, "Longsword>Javelin", false); err == nil {
			t.Fatalf("wrong source %q admitted", scope)
		}
	}
	seen := map[string]bool{}
	kinds = PaladinMasteryWeapons()
	for _, w := range weaponsTable {
		if slices.Contains(kinds, w.Name) {
			seen[w.Mastery] = true
		}
	}
	for property := range playedMasteries {
		if !seen[property] {
			t.Errorf("Paladin training lacks known weapon for %s", property)
		}
	}
}
