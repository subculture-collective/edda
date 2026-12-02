package srd521

import (
	"fmt"
	"slices"
)

// Savage Attacker and Great Weapon Fighting (SRD 5.2.1 PDF pp. 87-88; adapted,
// see Attribution) change the damage dice of the shared weapon attack, before
// any other damage is added to it.
//
// Great Weapon Fighting: when the attacker rolls damage for an attack with a
// Melee weapon held in two hands, any 1 or 2 on a damage die counts as a 3.
// Edda holds a weapon in two hands only when it has the Two-Handed property;
// the shared attack plays a Versatile weapon in one hand. The treatment is
// applied automatically and once: it never lowers a die.
//
// Savage Attacker: once per turn, when the attacker hits with a weapon, it
// rolls the weapon's damage dice twice and uses either roll. Only the weapon's
// dice are rolled twice; the modifier and every separate damage source are
// added once, after the choice.
const (
	// FeatSavageAttacker and FeatGreatWeaponFighting are the feat IDs.
	FeatSavageAttacker      = "savage-attacker"
	FeatGreatWeaponFighting = "great-weapon-fighting"
	// DamageChoice is the action kind that settles a Savage Attacker window;
	// its entries are the SavageFirst and SavageSecond rolls.
	DamageChoice = "combat-damage-choice"
	SavageFirst  = "first"
	SavageSecond = "second"
	gwfSource    = prefix + "feats/great-weapon-fighting"
	savageSource = prefix + "feats/savage-attacker"
	// gwfTreatedAs is the face a 1 or 2 counts as.
	gwfTreatedAs = 3
)

// WeaponDamageRoll is one roll of a weapon's damage dice. Raw holds the faces
// rolled when Great Weapon Fighting changed one; Dice are the faces used.
type WeaponDamageRoll struct {
	Dice []int `json:"dice"`
	Raw  []int `json:"raw,omitempty"`
}

// Sum is the total of the dice used.
func (d WeaponDamageRoll) Sum() int {
	total := 0
	for _, v := range d.Dice {
		total += v
	}
	return total
}

// SavageAttackerReceipt records the two rolls of a hit that used Savage
// Attacker. Chosen is 1 or 2 once the player chooses, and 0 while the choice
// waits.
type SavageAttackerReceipt struct {
	Rolls  []WeaponDamageRoll `json:"rolls"`
	Chosen int                `json:"chosen"`
}

// GreatWeaponFightingApplies reports a weapon attack that holds the weapon in
// two hands: a Melee weapon with the Two-Handed property.
func GreatWeaponFightingApplies(sheet *CharacterSheet, w Weapon) bool {
	return HasFeat(sheet, FeatGreatWeaponFighting) && !w.Ranged() && w.TwoHanded()
}

// treat counts each 1 and 2 as 3, and returns the raw faces only when a die
// changed.
func treat(dice []int) WeaponDamageRoll {
	out := WeaponDamageRoll{Dice: slices.Clone(dice)}
	for i, v := range out.Dice {
		if v < gwfTreatedAs {
			if out.Raw == nil {
				out.Raw = slices.Clone(dice)
			}
			out.Dice[i] = gwfTreatedAs
		}
	}
	return out
}

// setDamageDice makes roll the attack's weapon dice and recomputes its damage:
// the modifier plus the dice. It runs before any other damage is added.
func (r *AttackReceipt) setDamageDice(roll WeaponDamageRoll) {
	r.DamageDice = slices.Clone(roll.Dice)
	r.Damage = max(0, r.DamageModifier+roll.Sum())
}

// ApplyGreatWeaponFighting counts the 1s and 2s of a hit's weapon dice as 3s
// when the attack qualifies, and records what it changed. A miss has no dice.
func ApplyGreatWeaponFighting(sheet *CharacterSheet, w Weapon, r *AttackReceipt) {
	if r.Outcome == "miss" || len(r.DamageDice) == 0 || !GreatWeaponFightingApplies(sheet, w) {
		return
	}
	roll := treat(r.DamageDice)
	r.SourceIDs = append(r.SourceIDs, gwfSource)
	if roll.Raw != nil {
		r.GreatWeaponFighting = &roll
		r.setDamageDice(roll)
	}
}

// SavageAttackerReason names why this hit can't use Savage Attacker, or "".
// ownTurn says the attack is made on the attacker's own turn and usedThisTurn
// that it already used it this turn.
func SavageAttackerReason(sheet *CharacterSheet, r *AttackReceipt, ownTurn, usedThisTurn bool) string {
	switch {
	case !HasFeat(sheet, FeatSavageAttacker):
		return "Savage Attacker needs the feat."
	case !ownTurn:
		return "Savage Attacker works only on your own turn."
	case usedThisTurn:
		return "Savage Attacker was already used this turn."
	case r == nil || r.Outcome == "miss" || len(r.DamageDice) == 0:
		return "Savage Attacker needs a weapon hit."
	}
	return ""
}

// OpenSavageAttacker rolls the weapon's damage dice a second time, in place of
// nothing else, and leaves the receipt waiting for the player's choice: its
// damage is the first roll's until ChooseSavageAttacker settles it. Great
// Weapon Fighting has already treated the first roll, and treats the second.
func OpenSavageAttacker(sheet *CharacterSheet, w Weapon, r *AttackReceipt, dice Dice) error {
	if dice == nil || r == nil || len(r.DamageDice) == 0 || r.SavageAttacker != nil {
		return fmt.Errorf("a hit with weapon dice and a dice source are required")
	}
	first := WeaponDamageRoll{Dice: slices.Clone(r.DamageDice)}
	if r.GreatWeaponFighting != nil {
		first = *r.GreatWeaponFighting
	}
	second := WeaponDamageRoll{Dice: make([]int, 0, len(first.Dice))}
	for range first.Dice {
		value := dice.Intn(w.Damage.Sides)
		if value < 0 || value >= w.Damage.Sides {
			return fmt.Errorf("invalid damage die")
		}
		second.Dice = append(second.Dice, value+1)
	}
	if GreatWeaponFightingApplies(sheet, w) {
		second = treat(second.Dice)
	}
	r.SavageAttacker = &SavageAttackerReceipt{Rolls: []WeaponDamageRoll{first, second}}
	r.SourceIDs = append(r.SourceIDs, savageSource)
	return nil
}

// ChooseSavageAttacker uses roll 1 or 2 of an open window as the attack's
// weapon dice. Anything else, or a settled window, is refused.
func ChooseSavageAttacker(r *AttackReceipt, choice int) error {
	if r == nil || r.SavageAttacker == nil || r.SavageAttacker.Chosen != 0 || choice < 1 || choice > len(r.SavageAttacker.Rolls) {
		return fmt.Errorf("no Savage Attacker choice is open")
	}
	r.SavageAttacker.Chosen = choice
	roll := r.SavageAttacker.Rolls[choice-1]
	r.GreatWeaponFighting = nil
	if roll.Raw != nil {
		r.GreatWeaponFighting = &roll
	}
	r.setDamageDice(roll)
	return nil
}

// SavageChoiceNumber reads a choice entry: 1 for the first roll, 2 for the
// second, 0 for anything else.
func SavageChoiceNumber(entry string) int {
	switch entry {
	case SavageFirst:
		return 1
	case SavageSecond:
		return 2
	}
	return 0
}
