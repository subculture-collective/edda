package srd521

import "slices"

// Innate Sorcery's spell benefits (SRD 5.2.1 PDF p. 65; adapted, see
// Attribution): while it is active, the Sorcerer's spell save DC rises by 1
// and its attack rolls with Sorcerer spells have Advantage. The sheet lists an
// active Innate Sorcery at the campaign clock (ApplyInnateSorcery), so an
// expired or never started one gives nothing. The benefits belong to the
// Sorcerer's own Spellcasting: another class's DC, a weapon attack and a
// second copy of the bonus never get them.
const (
	// InnateSorceryDCBonus is the printed +1 to the spell save DC.
	InnateSorceryDCBonus = 1
	// InnateSorceryAdvantage labels the Advantage on a spell attack roll.
	InnateSorceryAdvantage = "Innate Sorcery"

	innateSorceryCapability = "innate-sorcery-active"
)

// InnateSorceryActive reports a Sorcerer sheet that lists an active Innate
// Sorcery.
func InnateSorceryActive(sheet *CharacterSheet) bool {
	return sheet != nil && sheet.Spellcasting != nil && sheet.Spellcasting.Ability == "charisma" && HasFeature(sheet, FeatureInnateSorcery) &&
		slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == innateSorceryCapability })
}

// InnateSorceryBonus is the save DC bonus Innate Sorcery gives the sheet's
// Sorcerer spells now: 1 while it is active, never more.
func InnateSorceryBonus(sheet *CharacterSheet) int {
	if InnateSorceryActive(sheet) {
		return InnateSorceryDCBonus
	}
	return 0
}

// SpellSaveDC is the caster's spell save DC: 8 plus the Proficiency Bonus and
// the spellcasting modifier, plus Innate Sorcery's bonus while it is active.
func SpellSaveDC(sheet *CharacterSheet) int {
	return 8 + sheet.Proficiency.Value + sheet.Spellcasting.Modifier.Value + InnateSorceryBonus(sheet)
}

// withInnateAdvantage adds Innate Sorcery's Advantage to a spell attack's
// facts while it is active, once. The caller's slice is not changed.
func withInnateAdvantage(sheet *CharacterSheet, facts IncomingAttack) IncomingAttack {
	if !InnateSorceryActive(sheet) || slices.Contains(facts.Advantage, InnateSorceryAdvantage) {
		return facts
	}
	facts.Advantage = append(slices.Clone(facts.Advantage), InnateSorceryAdvantage)
	return facts
}
