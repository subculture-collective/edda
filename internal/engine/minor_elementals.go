package engine

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// minorElementals rolls the extra damage of the caster's live Conjure Minor
// Elementals on an attack of the caster, of the type the attack names or else of the
// type the caster chose last, and returns the note saying why a named type added
// nothing. A hit needs a creature within the 15-foot Emanation, which only an
// encounter's ruled distance shows. A miss adds nothing and needs no note.
func minorElementals(sheet *srd521.CharacterSheet, encounter *combat.Encounter, target uuid.UUID, now int, attack *srd521.AttackReceipt, damageType string, dice srd521.Dice) (string, error) {
	slot, named := srd521.MinorElementalsSlot(sheet.Concentration, now), damageType != ""
	if slot == 0 {
		if !named {
			return "", nil
		}
		return " Conjure Minor Elementals is not live: its extra damage is not added.", nil
	}
	if attack.Outcome != "hit" && attack.Outcome != "critical-hit" {
		return "", nil
	}
	space := (*combat.Space)(nil)
	if activeEncounter(encounter) {
		space = encounter.SpaceOf(target)
	}
	if space == nil || space.Validate() != nil || *space.DistanceFeet > srd521.MinorElementalsEmanationFeet {
		if !named {
			return "", nil
		}
		return fmt.Sprintf(" The target is not in the %d-foot Emanation of Conjure Minor Elementals: its extra damage is not added.", srd521.MinorElementalsEmanationFeet), nil
	}
	if !named {
		damageType = srd521.MinorElementalsType(sheet.Concentration)
	}
	return "", srd521.ApplyMinorElementals(attack, slot, damageType, dice)
}
