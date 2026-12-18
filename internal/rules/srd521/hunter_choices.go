package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const HunterChoice = "hunter-choice"

// SplitHunterRest isolates a single source choice from canonical rest options.
func SplitHunterRest(entry string) (base, choice string, ok bool) {
	base, choice, found := strings.Cut(entry, "+hunter=")
	return base, choice, !found || (choice != "" && !strings.Contains(choice, "+"))
}

type HunterChoiceChange struct {
	Before string `json:"before"`
	After  string `json:"after"`
	Source string `json:"source"`
}

// ApplyHunterChoice applies one initial choice or one replacement after a
// completed rest. The preview calls it on a decoded copy to validate operands.
func ApplyHunterChoice(b *Build, sheet *CharacterSheet, choice string, replacement bool) (HunterChoiceChange, error) {
	f := b.Features
	if !IsClassFeatureFixture(sheet) || f == nil || b.Class != "ranger" || f.Subclass != Hunter {
		return HunterChoiceChange{}, fmt.Errorf("A chosen Hunter in the isolated Ranger class fixture is required.")
	}
	level := fixtureClassLevel(sheet, "ranger")
	var value *string
	var src string
	switch {
	case slices.Contains(HuntersPreyOptions(), choice) && validateHuntersPrey(b.Class, level, f.Subclass, choice) == nil:
		value, src = &f.HuntersPrey, huntersPreySource
	case validateDefensiveTactics(b.Class, level, f.Subclass, choice) == nil:
		value, src = &f.DefensiveTactics, subclassCatalogue+"choice/ranger/hunter/defensive-tactics"
	}
	if value == nil || choice == "" || *value == choice || replacement != (*value != "") {
		return HunterChoiceChange{}, fmt.Errorf("Choose an eligible unselected Hunter option initially, or the other option when completing a rest.")
	}
	r := HunterChoiceChange{Before: *value, After: choice, Source: src}
	*value = choice
	return r, nil
}
