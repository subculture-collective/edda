package srd521

import (
	"slices"
	"strings"
)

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

// InnateSorceryActive reports that active Innate Sorcery changes the sheet's
// spells: a Sorcerer's, not those of its other classes.
func InnateSorceryActive(sheet *CharacterSheet) bool {
	return innateSorceryOn(sheet) && sheet.Spellcasting != nil && sheet.Spellcasting.Ability == "charisma" && fixtureClassLevel(sheet, "sorcerer") > 0
}

// innateSorceryOn reports a character whose Innate Sorcery is active.
func innateSorceryOn(sheet *CharacterSheet) bool {
	return sheet != nil && HasFeature(sheet, FeatureInnateSorcery) &&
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
// the spellcasting modifier, plus Innate Sorcery's bonus while it is active. A
// spell cast from an item uses the item's own.
func SpellSaveDC(sheet *CharacterSheet) int {
	if item := sheet.Spellcasting.Item; item != nil {
		return item.SaveDC
	}
	return 8 + sheet.Proficiency.Value + sheet.Spellcasting.Modifier.Value + InnateSorceryBonus(sheet) + SpellDCBonus(sheet)
}

// SpellAttackModifier is the caster's spell attack bonus: the spellcasting
// modifier plus the Proficiency Bonus. A spell cast from an item uses the
// item's own.
func SpellAttackModifier(sheet *CharacterSheet) Value {
	casting := sheet.Spellcasting
	if item := casting.Item; item != nil {
		return derived(Term{Label: "Spell attack bonus of the " + item.Label, Value: item.Attack, SourceID: item.Source})
	}
	if casting.Ability == "" {
		// Whoever casts only from items adds nothing but the Proficiency Bonus.
		return derived(term("Spell attack proficiency", sheet.Proficiency.Value, "magic-items/spells-cast-from-items"))
	}
	return derived(term(strings.ToUpper(casting.Ability[:1])+casting.Ability[1:], casting.Modifier.Value, "character/ability-modifiers"), term("Spell attack proficiency", sheet.Proficiency.Value, CohortClass(sheet)+"/spellcasting"))
}

// SpellsPassHalfCover reports a caster whose spell attacks ignore Half Cover: one
// who holds a Wand of the War Mage.
func SpellsPassHalfCover(sheet *CharacterSheet) bool { return sheet.pastHalfCover }

// withInnateAdvantage adds Innate Sorcery's Advantage to a spell attack's
// facts while it is active, once. The caller's slice is not changed.
func withInnateAdvantage(sheet *CharacterSheet, facts IncomingAttack) IncomingAttack {
	// A spell that the caster's own Wish duplicates is still theirs.
	item := sheet.Spellcasting.Item
	if !InnateSorceryActive(sheet) || item != nil && item.PaidSlot == 0 || slices.Contains(facts.Advantage, InnateSorceryAdvantage) {
		return facts
	}
	facts.Advantage = append(slices.Clone(facts.Advantage), InnateSorceryAdvantage)
	return facts
}
