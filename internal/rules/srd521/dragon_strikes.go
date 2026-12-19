package srd521

import (
	"fmt"
	"slices"

	"github.com/google/uuid"
)

const (
	// DraconicSpiritRendReach is the reach of a Draconic Spirit's Rend.
	DraconicSpiritRendReach = 10
	// DraconicSpiritBreathFeet is the length of its breath cone.
	DraconicSpiritBreathFeet = 30
)

// DraconicSpiritDamageType reports whether kind is one of the types the
// source permits the spirit to choose when it is summoned.
func DraconicSpiritDamageType(kind string) bool {
	return slices.Contains(DraconicSpiritDamageTypes, kind)
}

// DraconicBreathReceipt records one creature's Dexterity saving throw against
// the spirit's Breath Weapon. It contains only the rolled public result, not
// a target's base save modifier or other hidden defenses.
type DraconicBreathReceipt struct {
	RulesVersion string    `json:"rules_version"`
	CastID       string    `json:"cast_id"`
	SpiritID     uuid.UUID `json:"spirit_id"`
	CreatureID   uuid.UUID `json:"creature_id"`
	Creature     string    `json:"creature"`
	Save         SaveRoll  `json:"save"`
	Dice         []int     `json:"damage_dice"`
	DamageType   string    `json:"damage_type"`
	Damage       int       `json:"damage"`
	SourceIDs    []string  `json:"source_ids"`
}

// DraconicSpiritRendCount is the exact number of Rend attacks in the spirit's
// Multiattack for the slot that made it.
func DraconicSpiritRendCount(slot int) int {
	if slot < 5 || slot > 9 {
		return 0
	}
	return slot / 2
}

// ResolveDraconicSpiritRend rolls one Rend. attackBonus is the summoner's
// spell attack modifier, supplied by the authoritative casting sheet.
func ResolveDraconicSpiritRend(slot, attackBonus, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	if DraconicSpiritRendCount(slot) == 0 || armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("unsupported Draconic Spirit Rend")
	}
	r, err := resolveAttackRoll("srd-5.2.1", "Draconic Spirit Rend", derived(term("Caster spell attack modifier", attackBonus, "spells/summon-dragon")), 4+slot, 6, "piercing", armorClass, target, dice)
	if err != nil {
		return nil, err
	}
	r.SourceIDs = targetSources(r, SourceID(SummonDragonSpell))
	return r, nil
}

// RollDraconicSpiritBreath rolls the shared 2d6 breath damage. Saving throws
// and damage application are deliberately handled by the encounter engine,
// once for each currently ruled creature in the cone.
func RollDraconicSpiritBreath(kind string, dice Dice) (DamageRoll, error) {
	if !DraconicSpiritDamageType(kind) || dice == nil {
		return DamageRoll{}, fmt.Errorf("unsupported Draconic Spirit breath")
	}
	rolls, total, err := RollCohortDice(2, 6, dice)
	if err != nil {
		return DamageRoll{}, err
	}
	return DamageRoll{Type: kind, Dice: rolls, Total: total}, nil
}
