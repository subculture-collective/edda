package srd521

import (
	"slices"
	"strings"
)

const (
	ImprovedCritical = "improved-critical"
	SuperiorCritical = "superior-critical"
)

func championCriticalSource(minimum int) string {
	id := ImprovedCritical
	if minimum == 18 {
		id = SuperiorCritical
	}
	return subclassCatalogue + "feature/fighter/champion/" + id
}

// IsChampionFixture accepts the subclass choice fixture and the progression
// fixture. Each benefit still requires its own playable, sourced capability.
func IsChampionFixture(sheet *CharacterSheet) bool {
	return (IsCreationChoiceFixture(sheet) || IsClassFeatureFixture(sheet)) &&
		(strings.HasPrefix(sheet.Scope, "fighter-") || fixtureClassLevel(sheet, "fighter") > 0) && slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
		return c.ID == "champion" && c.SourceID == subclassCatalogue+"subclass/fighter/champion"
	})
}

// ChampionCriticalMinimum is resolved from an admitted Fighter subclass's
// executable capabilities, not its name, total level, or occupied hand.
func ChampionCriticalMinimum(sheet *CharacterSheet) int {
	if !IsChampionFixture(sheet) {
		return 20
	}
	for _, t := range []struct {
		id      string
		minimum int
	}{{SuperiorCritical, 18}, {ImprovedCritical, 19}} {
		if slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
			return c.Playable && c.ID == t.id && c.SourceID == championCriticalSource(t.minimum)
		}) {
			return t.minimum
		}
	}
	return 20
}

func naturalCritical(die, threshold int) bool {
	if threshold != 18 && threshold != 19 {
		threshold = 20
	}
	return die >= threshold
}

// ChampionCriticalPreview is a source-backed note shown only for physical attacks.
func ChampionCriticalPreview(sheet *CharacterSheet) (string, string) {
	switch threshold := ChampionCriticalMinimum(sheet); threshold {
	case 18:
		return "Superior Critical: natural 18–20 on this physical attack is a Critical Hit; double only damage dice.", championCriticalSource(threshold)
	case 19:
		return "Improved Critical: natural 19–20 on this physical attack is a Critical Hit; double only damage dice.", championCriticalSource(threshold)
	}
	return "", ""
}
