package srd521

import "strings"

// TrueStrikeTraining reads the caster's class weapon training without opening
// ordinary weapon actions for a character that only casts. pact says that the
// weapon is the one a Warlock's Pact of the Blade bonds.
func TrueStrikeTraining(sheet *CharacterSheet, w Weapon, pact bool) bool {
	return sheet != nil && IsSpellCohortFixture(sheet) && sheet.Spellcasting != nil &&
		(sheet.weaponClass(scopeClass(sheet), w.ItemWeapon) != "" || sheet.BowItem(w).Value > 0 || pact && PactWeaponBonded(sheet, w.ID))
}

func scopeClass(sheet *CharacterSheet) string {
	class, _, _ := strings.Cut(sheet.Scope, "-")
	return class
}

func TrueStrikeModifier(sheet *CharacterSheet, w Weapon, pact bool) (Value, error) {
	return weaponModifierFor(sheet, w, sheet.Spellcasting.Ability, pact)
}

// TrueStrikeRadiantDice follows total character level, not class level.
func TrueStrikeRadiantDice(totalLevel int) int {
	switch {
	case totalLevel > 20:
		return 0
	case totalLevel >= 17:
		return 3
	case totalLevel >= 11:
		return 2
	case totalLevel >= 5:
		return 1
	default:
		return 0
	}
}

func TrueStrikeRadiant(totalLevel int, outcome string, dice Dice) (*ExtraDamage, error) {
	count := TrueStrikeRadiantDice(totalLevel)
	if count == 0 || (outcome != "hit" && outcome != "critical-hit") {
		return nil, nil
	}
	if outcome == "critical-hit" {
		count *= 2
	}
	rolls, damage, err := RollCohortDice(count, 6, dice)
	if err != nil {
		return nil, err
	}
	return &ExtraDamage{Dice: rolls, Damage: damage, DamageType: "radiant"}, nil
}
