package srd521

import (
	"slices"
	"testing"
)

func TestRangerMasterySelectionIsOwnClassAndKnownWeapon(t *testing.T) {
	f := rangerBuild(t, 1)
	sheet, err := f.project()
	if err != nil {
		t.Fatal(err)
	}
	initial, err := RangerMasterySelection(sheet, nil, "Dagger>Greatsword", false)
	if err != nil || !slices.Equal(initial, []string{"Dagger", "Greatsword"}) {
		t.Fatalf("initial %v: %v", initial, err)
	}
	swapped, err := RangerMasterySelection(sheet, initial, "Greatsword>Longbow", true)
	if err != nil || !slices.Equal(swapped, []string{"Dagger", "Longbow"}) || initial[1] != "Greatsword" {
		t.Fatalf("swap %v: %v", swapped, err)
	}
	for _, tc := range []struct {
		scope, choice string
		replacement   bool
	}{
		{"fighter-20-features-isolated-fixture", "Dagger>Greatsword", false},
		{"ranger-0-features-isolated-fixture", "Dagger>Greatsword", false},
		{sheet.Scope, "Longbow>Longsword", true},
		{sheet.Scope, "Greatsword>Dagger", true},
	} {
		wrong := *sheet
		wrong.Scope = tc.scope
		var prior []string
		if tc.replacement {
			prior = initial
		}
		if got, err := RangerMasterySelection(&wrong, prior, tc.choice, tc.replacement); err == nil || got != nil {
			t.Fatalf("accepted wrong source or operand %+v: %v", tc, got)
		}
	}
}
