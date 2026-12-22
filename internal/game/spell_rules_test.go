package game

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// The preview says what every spell on a class list does. True Strike has weapon
// controls of its own instead.
func TestEverySpellHasAPreviewText(t *testing.T) {
	for _, class := range []string{"bard", "cleric", "druid", "paladin", "ranger", "sorcerer", "warlock", "wizard"} {
		for _, listed := range srd521.ClassSpellList(class) {
			if spell, ok := srd521.CohortSpellByID(listed.ID); ok && spell.ID != srd521.TrueStrikeSpell && len(cohortRules[spell.ID]) < 20 {
				t.Errorf("%s: %s has no text: %q", class, spell.ID, cohortRules[spell.ID])
			}
		}
	}
}
