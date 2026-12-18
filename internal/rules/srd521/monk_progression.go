package srd521

import (
	"fmt"
	"slices"
)

// Each choice belongs to a particular Monk level. Advancement records the
// entitlement only. Subclass and feat selection have their own confirmations.
var monkChoices = func() []monkFeature {
	choices := []monkFeature{{subclassLevel, "monk-subclass", "Monk Subclass choice", subclassCatalogue + "choice/monk/subclass"}}
	for _, level := range asiLevels("monk") {
		choices = append(choices, monkFeature{
			level, fmt.Sprintf("ability-score-improvement-%d", level),
			fmt.Sprintf("Ability Score Improvement or another qualified feat (level %d)", level),
			subclassCatalogue + "choice/monk/ability-score-improvement",
		})
	}
	return append(choices, monkFeature{19, "epic-boon", "Epic Boon or another qualified feat", subclassCatalogue + "choice/monk/epic-boon"})
}()

func projectMonkChoices(sheet *CharacterSheet, level int) {
	for _, choice := range monkChoices {
		if choice.level <= level {
			sheet.Capabilities = append(sheet.Capabilities, Capability{choice.id, choice.label, choice.source, false})
		}
	}
}

// MonkGains returns the new grants from one adjacent Monk row (PDF pp. 49–52).
// Capacity changes apply even when a row has no new feature for this subclass.
func (t LevelTransition) MonkGains(b *Build) []MonkGrant {
	if t.Class != "monk" || t.Entry {
		return nil
	}
	var gains []MonkGrant
	for _, features := range [][]monkFeature{monkFeatures, monkChoices} {
		for _, f := range features {
			if f.level == t.ClassLevel {
				gains = append(gains, MonkGrant{f.id, f.label, f.source})
			}
		}
	}
	if b.Monk != nil && b.Monk.Subclass == OpenHand {
		hand, _ := classSubclass("monk")
		for _, f := range hand.Features {
			if f.Level == t.ClassLevel {
				gains = append(gains, MonkGrant{f.ID, f.Name, hand.FeatureSourceID(f.ID)})
			}
		}
	}
	return gains
}

func monkTransition(t LevelTransition, b *Build, sheet *CharacterSheet) (LevelTransition, bool) {
	if t.Class != "monk" || t.Entry {
		return t, true
	}
	if t.Raise {
		if _, err := validateMulticlass(b, t.From); err != nil {
			return LevelTransition{}, false
		}
	} else {
		if b.Monk.Profile != MonkFixtureProfile || !b.Monk.Entitled || !validMonkUses(b.Monk, b.Abilities, t.From) {
			return LevelTransition{}, false
		}
		t.ClassLevel = t.From + 1
	}
	if t.ClassLevel != sheet.MonkLevel+1 || t.ClassLevel < 2 || t.ClassLevel > t.From+1 || t.From >= 20 {
		return LevelTransition{}, false
	}
	t.sources = append(t.sources, fmt.Sprintf("%slevel/monk/%d", subclassCatalogue, t.ClassLevel))
	for _, grant := range t.MonkGains(b) {
		// A different class can already supply Extra Attack or Evasion.
		// The multiclass projection combines overlapping grants by ID.
		if slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
			return c.ID == grant.ID && (!t.Raise || c.SourceID == grant.SourceID)
		}) {
			return LevelTransition{}, false
		}
		t.sources = append(t.sources, grant.SourceID)
	}
	return t, true
}
