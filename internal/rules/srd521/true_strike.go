package srd521

// TrueStrikeTraining reads the pinned Sorcerer's simple-weapon training
// without opening ordinary weapon actions for the isolated caster.
func TrueStrikeTraining(sheet *CharacterSheet, w Weapon) bool {
	return sheet != nil && IsSpellCohortFixture(sheet) && sheet.Spellcasting != nil &&
		sheet.Spellcasting.Ability == "charisma" && CasterClassLevel(sheet) >= 1 && CasterClassLevel(sheet) <= 4 &&
		w.ProficiencyCategory == "simple"
}

func TrueStrikeModifier(sheet *CharacterSheet, w Weapon) (Value, error) {
	return weaponModifierFor(sheet, w, sheet.Spellcasting.Ability, false)
}
