package srd521

import (
	"slices"
	"strings"
)

// Wild Companion (Druid level 2, SRD 5.2.1 p. 43; #650): Find Familiar as a
// Magic action with no Material component, paid with one spell slot or one
// Wild Shape use. The familiar is Fey and lasts until the Druid completes a
// Long Rest. It is the same spell and the same one familiar as Find Familiar.
const (
	FeatureWildCompanion = "wild-companion"
	WildCompanionSource  = prefix + "classes/druid/features/wild-companion"
	WildCompanionLevel   = 2

	wildCompanionSlotPrefix  = "companion-slot-"
	wildCompanionShapePrefix = "companion-shape-"
)

// WildCompanionForm reads a Wild Companion casting choice: the form, and
// whether it is paid with a Wild Shape use instead of a spell slot.
func WildCompanionForm(choice string) (form string, shape, ok bool) {
	form, shape = strings.CutPrefix(choice, wildCompanionShapePrefix)
	if !shape {
		var slot bool
		if form, slot = strings.CutPrefix(choice, wildCompanionSlotPrefix); !slot {
			return "", false, false
		}
	}
	if !IsFamiliarForm(form) {
		return "", false, false
	}
	return form, shape, true
}

// WildCompanionCast reports a Wild Companion casting choice.
func WildCompanionCast(choice string) bool {
	_, _, ok := WildCompanionForm(choice)
	return ok
}

// WildCompanionShapeCast reports the casting paid with a Wild Shape use.
func WildCompanionShapeCast(choice string) bool {
	_, shape, ok := WildCompanionForm(choice)
	return ok && shape
}

// hasWildCompanion reports a casting Druid of level 2 or higher.
func hasWildCompanion(b *Build, level int) bool {
	return isDruidCaster(b) && level >= WildCompanionLevel
}

// wildCompanionAccessReason refuses every way of casting or acting on Find
// Familiar that the Druid feature does not give this caster.
func wildCompanionAccessReason(b *Build, level int, spell CohortSpell, choice string, slot int) string {
	switch {
	case spell.ID != FindFamiliarSpell || !hasWildCompanion(b, level):
		return "Wild Companion requires Druid level 2 and casts only Find Familiar."
	case FamiliarFollowUp(choice):
		if slot != 0 {
			return "Familiar follow-up spends no slot."
		}
	case !WildCompanionCast(choice):
		return "A Druid casts Find Familiar only through Wild Companion."
	case WildCompanionShapeCast(choice):
		if slot != 0 {
			return "This casting spends a Wild Shape use, not a spell slot."
		}
		if b.Features.WildShapeSpent >= WildShapeUses(level) {
			return "No Wild Shape use remains."
		}
	case slot < 1:
		return "Choose a spell slot, or pay with a Wild Shape use."
	}
	return ""
}

// wildCompanionSpell is the sheet's Find Familiar entry for a Druid.
func wildCompanionSpell(b *Build, level int) Spell {
	spell, _ := CohortSpellByID(FindFamiliarSpell)
	uses := WildShapeUses(level) - b.Features.WildShapeSpent
	choices := []SpellChoice{}
	for _, form := range FamiliarForms() {
		label := "Wild Companion: Fey " + titleSlug(form)
		choices = append(choices, SpellChoice{ID: wildCompanionSlotPrefix + form, Label: label + " (Magic action; one spell slot)"})
		if uses > 0 {
			choices = append(choices, SpellChoice{ID: wildCompanionShapePrefix + form, Label: label + " (Magic action; one Wild Shape use)", Slotless: true})
		}
	}
	for _, c := range chainCastChoices(false) {
		if FamiliarFollowUp(c.ID) {
			choices = append(choices, c)
		}
	}
	slots := []int{}
	for i, n := range FullCasterSlots(level) {
		if n > 0 {
			slots = append(slots, i+1)
		}
	}
	components := verbalComponents(spell)
	if spell.Somatic {
		components = append(components, "somatic")
	}
	spell.MaterialText, spell.Costly = "", false
	return Spell{ID: FindFamiliarSpell, Label: "Find Familiar (Wild Companion)", Known: true, Prepared: true, Playable: true, Components: slices.Clip(components), ComponentsAvailable: b.Casting.CohortComponents(spell) == "", SlotLevels: slots, SourceID: WildCompanionSource, Choices: choices, ChoiceRequired: true}
}
