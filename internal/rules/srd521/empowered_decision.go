package srd521

import (
	"strconv"
	"strings"
)

const EmpoweredDecision = "empowered-spell"
const EmpoweredAccept = "empowered-accept"

// EmpoweredChoiceIndices accepts distinct one-based damage die ordinals.
// The ordered canonical list prevents ambiguous or duplicated selections.
func EmpoweredChoiceIndices(choice string, count, limit int) ([]int, bool) {
	if choice == EmpoweredAccept {
		return nil, true
	}
	raw, ok := strings.CutPrefix(choice, EmpoweredDecision+":")
	if !ok || raw == "" || len(raw) > 100 {
		return nil, false
	}
	parts := strings.Split(raw, ",")
	if len(parts) > limit || len(parts) > count {
		return nil, false
	}
	out := make([]int, 0, len(parts))
	prev := 0
	for _, part := range parts {
		n, err := strconv.Atoi(part)
		if err != nil || n <= prev || n > count || strconv.Itoa(n) != part {
			return nil, false
		}
		prev = n
		out = append(out, n-1)
	}
	return out, true
}

// EmpoweredHitSpec checks exactly the qualified immediate, one-type damage
// owner and its original count and faces (including critical dice).
func EmpoweredHitSpec(spell CohortSpell, level, slot int, attack *AttackReceipt) (int, bool) {
	if !SeekingDecisionSpell(spell.ID) || attack == nil || attack.Kind != SpellCast || attack.Weapon != spell.Label || (attack.Outcome != "hit" && attack.Outcome != "critical-hit") {
		return 0, false
	}
	d, ok := AttackSpellByID(spell.ID)
	if !ok || d.Type != attack.DamageType {
		return 0, false
	}
	n := CantripTier(level)
	if spell.Level > 0 {
		n = d.Dice + slot - spell.Level
	}
	if attack.Outcome == "critical-hit" {
		n *= 2
	}
	if n <= 0 || n != len(attack.DamageDice) {
		return 0, false
	}
	sum := 0
	for _, face := range attack.DamageDice {
		if face < 1 || face > d.Sides {
			return 0, false
		}
		sum += face
	}
	// Elemental Affinity is the only bonus the isolated Sorcerer adds.
	if attack.SpellBonus < 0 || sum+attack.SpellBonus != attack.Damage || attack.PotentSpellcasting != 0 || attack.SpellModifier != 0 || attack.AgonizingBlast != 0 {
		return 0, false
	}
	return d.Sides, true
}
