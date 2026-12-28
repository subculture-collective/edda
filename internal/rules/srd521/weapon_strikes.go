package srd521

import "fmt"

// A Barbarian's Reckless Attack and Brutal Strike, and a Monk's Martial Arts
// and Stunning Strike, on an attack with a weapon (SRD 5.2.1 PDF pp. 29-30 and
// 50-51; adapted, see Attribution). The Unarmed Strike has the same features
// through its own entry (unarmed.go).

// AttackAbility is the ability an attack with w rolls: a live Shillelagh's
// spellcasting ability when the facts name one, a pact weapon's, or the
// weapon's own.
func AttackAbility(sheet *CharacterSheet, w Weapon, facts IncomingAttack) string {
	return attackAbility(sheet, w, facts)
}

// MartialArtsReason names why Martial Arts changes nothing about a Monk's
// attack with w, or "". onlyMonkWeapons says the Monk wields nothing else; the
// sheet withholds the feature while the Monk wears armor or carries a Shield.
func MartialArtsReason(sheet *CharacterSheet, w Weapon, onlyMonkWeapons bool) string {
	switch {
	case !IsMonkFixture(sheet):
		return "Martial Arts needs a Monk."
	case !MonkWeapon(w.ItemWeapon):
		return fmt.Sprintf("Martial Arts doesn't apply: the %s is not a Monk weapon.", w.Name)
	case !HasFeature(sheet, FeatureMartialArts):
		return "Martial Arts is withheld while you wear armor or carry a Shield."
	case !onlyMonkWeapons:
		return "Martial Arts doesn't apply while you wield anything but Monk weapons."
	}
	return ""
}

// MonkAttack is the Monk weapon w as Martial Arts attacks with it: its own
// damage die or the Martial Arts die, whichever is larger, and the higher of
// Strength and Dexterity unless the attack chose one. Both are the Monk's
// choice, and neither choice is ever worse.
func MonkAttack(sheet *CharacterSheet, w Weapon) Weapon {
	if w.ID == Torch {
		return w
	}
	sides, err := MartialArtsWeaponDie(sheet.MonkLevel, w.ItemWeapon, w.BothHands, true, true)
	if err != nil {
		return w
	}
	if w.Damage.Dice*(w.Damage.Sides+1) < sides+1 {
		w.Damage.Dice, w.Damage.Sides = 1, sides
	}
	if w.chosenAbility == "" {
		w.chosenAbility = finesseAbility(sheet)
	}
	return w
}

// WeaponStrikeReason names why the attack with w, which rolls ability, can't
// have the Barbarian and Monk options it asks for, or "". What the turn has
// already spent is the encounter's to check.
func WeaponStrikeReason(sheet *CharacterSheet, w Weapon, o WeaponOptions, ability string) string {
	if o.Reckless {
		if reason := RecklessReason(sheet, false); reason != "" {
			return reason
		}
	}
	if len(o.Brutal) > 0 {
		if reason := BrutalStrikeReason(sheet, o.Brutal[0], true, nil); reason != "" {
			return reason
		}
		if ability != "strength" {
			return "Brutal Strike needs an attack roll that uses Strength."
		}
		if len(o.Brutal) == 2 {
			if reason := BrutalSecondReason(sheet, o.Brutal[0], o.Brutal[1]); reason != "" {
				return reason
			}
		}
	}
	if o.Stun {
		if reason := StunReason(sheet, 0); reason != "" {
			return reason
		}
		if !MonkWeapon(w.ItemWeapon) {
			return "Stunning Strike needs an Unarmed Strike or a Monk weapon: a Simple Melee weapon, or a Martial Melee weapon with the Light property."
		}
	}
	return ""
}
