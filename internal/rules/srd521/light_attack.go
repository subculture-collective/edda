package srd521

import "fmt"

// Light and Nick (SRD 5.2.1 PDF pp. 89-90, Light and Nick; adapted, see
// Attribution). When a creature takes the Attack action on its turn and
// attacks with a Light weapon, it can make one extra attack later on the same
// turn with a different Light weapon, using its Bonus Action. The extra attack
// adds no positive ability modifier to its damage. With the Nick mastery of the
// weapon making the extra attack, it is made as part of the Attack action
// instead, without the Bonus Action, still once per turn.

// LightAttackReason names why w can't make the Light property's extra attack
// with the chosen options, or "". mastery is the attacker's mastery property
// of w.
func LightAttackReason(w Weapon, mastery string, o WeaponOptions) string {
	switch {
	case !o.Light && !o.Nick:
		return ""
	case !w.Has("light"):
		return "The Light property's extra attack needs a Light weapon."
	case o.Nick && (mastery != MasteryNick || o.NoMastery):
		return "Nick needs a weapon with the Nick property that you chose for Weapon Mastery."
	}
	return ""
}

// ResolveLightAttack rolls the Light property's extra attack with w. On a hit
// it deals the weapon's damage without the ability modifier, unless that
// modifier is negative; a Magic Weapon bonus still adds.
func ResolveLightAttack(sheet *CharacterSheet, w Weapon, armorClass int, facts IncomingAttack, dice Dice) (*AttackReceipt, error) {
	if sheet == nil || !w.Has("light") {
		return nil, fmt.Errorf("a supported sheet and a Light weapon are required")
	}
	modifier := sheet.Abilities[attackAbility(sheet, w, facts)].Modifier.Value
	// Two-Weapon Fighting adds the modifier to this extra attack's damage
	// (PDF p. 88); the Light property alone adds none unless it is negative.
	if !HasFeat(sheet, "two-weapon-fighting") {
		modifier = min(0, modifier)
	}
	r, err := resolveWeaponAttack(sheet, w, armorClass, facts, dice, modifier)
	if err == nil && HasFeat(sheet, "two-weapon-fighting") {
		r.SourceIDs = append(r.SourceIDs, twfSource)
	}
	return r, err
}
