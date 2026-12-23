package srd521

import "fmt"

// Phantasmal Killer (SRD 5.2.1 PDF p. 152; adapted, see Attribution): a level
// 4 Action cast, Verbal and Somatic, at a creature the caster can see within
// 120 feet, with Concentration for up to 1 minute. The target makes a Wisdom
// saving throw. On a failure it takes 4d10 Psychic damage and has
// Disadvantage on ability checks and attack rolls for the duration; on a
// success it takes half as much and the spell ends. At the end of each of its
// turns it saves again: a failure deals the Psychic damage again, a success
// ends the spell. A slot above 4 adds 1d10 for each level.
const (
	PhantasmalKillerSpell = "phantasmal-killer"
	PhantasmalSides       = 10
	// PhantasmalDisadvantage labels the Disadvantage on the target's attack
	// rolls.
	PhantasmalDisadvantage = "Phantasmal Killer: the target is gripped by an illusion of its deepest fears"
)

// PhantasmalDice is the d10 count of the spell's damage with slot.
func PhantasmalDice(slot int) int { return 4 + max(0, slot-4) }

// RollPhantasmal rolls the spell's Psychic dice for a slot of level 4 to 9.
func RollPhantasmal(slot int, dice Dice) ([]int, int, error) {
	if slot < 4 || slot > 9 {
		return nil, 0, fmt.Errorf("Phantasmal Killer takes a slot of level 4 to 9")
	}
	rolls, total, _, err := RollSpellDamage(PhantasmalDice(slot), PhantasmalSides, "psychic", dice)
	return rolls, total, err
}
