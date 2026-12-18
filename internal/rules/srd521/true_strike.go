package srd521

import "strings"

// TrueStrikeTraining reads the pinned Sorcerer's simple-weapon training
// without opening ordinary weapon actions for the isolated caster.
func TrueStrikeTraining(sheet *CharacterSheet, w Weapon) bool {
	return sheet != nil && IsSpellCohortFixture(sheet) && sheet.Spellcasting != nil &&
		sheet.Spellcasting.Ability == "charisma" && CasterClassLevel(sheet) >= 1 && CasterClassLevel(sheet) <= 20 && strings.HasPrefix(sheet.Scope, "sorcerer-") &&
		w.ProficiencyCategory == "simple"
}

func TrueStrikeModifier(sheet *CharacterSheet, w Weapon) (Value, error) {
	return weaponModifierFor(sheet, w, sheet.Spellcasting.Ability, false)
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
