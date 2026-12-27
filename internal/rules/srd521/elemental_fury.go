package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Elemental Fury and Improved Elemental Fury (SRD 5.2.1 PDF p. 43; adapted,
// see Attribution) on the isolated Druid fixture. A Druid of level 7 or more
// holds exactly one option, recorded in the class feature fixture:
//
//   - Potent Spellcasting adds the Wisdom modifier to the damage a Druid
//     cantrip deals: the cantrip's own damage only, not a leveled spell, a
//     cantrip that is not the Druid's or healing. A negative modifier
//     lowers the damage, which never falls below 0. From level 15 a Druid
//     cantrip with a range of 10 feet or more gains 300 feet of range.
//   - Primal Strike adds 1d8 Cold, Fire, Lightning or Thunder damage, the
//     type chosen on a hit, once on each of the Druid's turns, when its own
//     weapon attack roll or its Wild Shape Beast form's attack roll hits a
//     creature. From level 15 it is 2d8. A miss, a saving throw, another
//     creature's turn or an unshaped Beast attack never triggers it, and the
//     bonus never stacks with the 1d8.
//
// The Improved option improves only the chosen one.
const (
	ElementalFuryLevel         = 7
	ImprovedElementalFuryLevel = 15

	ElementalFuryPotent = "potent-spellcasting"
	ElementalFuryPrimal = "primal-strike"

	// FeaturePotentSpellcasting and FeaturePrimalStrike are the capability
	// rows of the chosen option.
	FeaturePotentSpellcasting = "druid-potent-spellcasting"
	FeaturePrimalStrike       = "primal-strike"

	PotentMinimumRangeFeet = 10
	PotentAddedRangeFeet   = 300

	elementalFurySource = prefix + "druid/elemental-fury"
	improvedFurySource  = prefix + "druid/improved-elemental-fury"
)

// PrimalStrikeTypes are the damage types Primal Strike offers.
var PrimalStrikeTypes = strings.Fields("cold fire lightning thunder")

// validateElementalFury checks a saved Elemental Fury option: only a Druid of
// level 7 or more holds one, and it is one of the two options.
func validateElementalFury(class string, level int, f *FeatureFixture) error {
	switch f.ElementalFury {
	case "":
		return nil
	case ElementalFuryPotent, ElementalFuryPrimal:
		if class == "druid" && level >= ElementalFuryLevel {
			return nil
		}
	}
	return fmt.Errorf("Elemental Fury is a Druid's level 7 choice of Potent Spellcasting or Primal Strike")
}

// projectElementalFury lists the chosen option as a capability row.
func projectElementalFury(sheet *CharacterSheet, level int, f *FeatureFixture) {
	switch f.ElementalFury {
	case ElementalFuryPotent:
		label := "Potent Spellcasting (Elemental Fury: add your Wisdom modifier to the damage of a Druid cantrip)"
		if level >= ImprovedElementalFuryLevel {
			label = "Potent Spellcasting (Elemental Fury: add your Wisdom modifier to the damage of a Druid cantrip; a Druid cantrip with a range of 10 feet or more gains 300 feet)"
		}
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeaturePotentSpellcasting, label, elementalFurySource, true})
	case ElementalFuryPrimal:
		sheet.Capabilities = append(sheet.Capabilities, Capability{FeaturePrimalStrike, fmt.Sprintf("Primal Strike (Elemental Fury: once per turn, +%dd8 Cold, Fire, Lightning or Thunder damage on a weapon or Wild Shape Beast attack hit)", PrimalStrikeDice(level)), elementalFurySource, true})
	}
}

// isDruidCantrip reports a cantrip the sheet's Druid casts as its own: on the
// printed Druid list, or one of its Circle of the Land spells, which are Druid
// spells for it.
func isDruidCantrip(sheet *CharacterSheet, id string) bool {
	spell, ok := CohortSpellByID(id)
	if !ok || spell.Level != 0 {
		return false
	}
	if _, listed := DruidListSpell(id); listed {
		return true
	}
	return slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "circle-spell:"+id })
}

// PotentCantripBonus is the Wisdom modifier Potent Spellcasting adds to the
// damage of a Druid cantrip, or 0 when the sheet does not have it or the spell
// is not a Druid cantrip.
func PotentCantripBonus(sheet *CharacterSheet, spell CohortSpell) int {
	if !HasFeature(sheet, FeaturePotentSpellcasting) || DruidLevel(sheet) < 1 || sheet.Spellcasting == nil || spell.Level != 0 || !isDruidCantrip(sheet, spell.ID) {
		return 0
	}
	return sheet.Spellcasting.Modifier.Value
}

// PotentRange is the range of a cantrip the Improved Potent Spellcasting
// reaches: a Druid cantrip of 10 feet or more gains 300 feet at Druid level
// 15. A Touch, Self or shorter range, a leveled spell and another class's
// cantrip keep their range.
func PotentRange(sheet *CharacterSheet, spell CohortSpell, rangeFeet int) int {
	if !HasFeature(sheet, FeaturePotentSpellcasting) || DruidLevel(sheet) < ImprovedElementalFuryLevel || spell.Level != 0 || rangeFeet < PotentMinimumRangeFeet || !isDruidCantrip(sheet, spell.ID) {
		return rangeFeet
	}
	return rangeFeet + PotentAddedRangeFeet
}

// PrimalStrikeDice is the d8 count at Druid level: one, then two from level 15.
func PrimalStrikeDice(level int) int {
	switch {
	case level >= ImprovedElementalFuryLevel:
		return 2
	case level >= ElementalFuryLevel:
		return 1
	}
	return 0
}

// PrimalStrikeReason names why a hit gets no Primal Strike, or "". beast says
// the hit is a Wild Shape Beast form's attack, which also triggers it; any
// other weapon attack roll of the Druid's own does too.
func PrimalStrikeReason(sheet *CharacterSheet, hit, ownTurn, usedThisTurn bool) string {
	switch {
	case !HasFeature(sheet, FeaturePrimalStrike):
		return "Primal Strike needs a Druid of level 7 or higher that chose it for Elemental Fury."
	case !ownTurn:
		return "Primal Strike works only on your own turn."
	case usedThisTurn:
		return "Primal Strike was already used this turn."
	case !hit:
		return "Primal Strike needs a hit."
	}
	return ""
}

// ApplyPrimalStrike rolls Primal Strike's d8s as a separate damage part of
// damageType, twice the dice on a Critical Hit. Like Radiant Strikes it is not
// added to r.Damage.
func ApplyPrimalStrike(sheet *CharacterSheet, r *AttackReceipt, damageType string, dice Dice) error {
	if !slices.Contains(PrimalStrikeTypes, damageType) {
		return fmt.Errorf("Primal Strike deals Cold, Fire, Lightning or Thunder damage")
	}
	before := r.Damage
	extra, err := rollExtra(r, 8, PrimalStrikeDice(DruidLevel(sheet)), dice)
	if err != nil {
		return err
	}
	r.Damage = before
	extra.DamageType = damageType
	r.PrimalStrike = extra
	r.SourceIDs = append(r.SourceIDs, elementalFurySource)
	if DruidLevel(sheet) >= ImprovedElementalFuryLevel {
		r.SourceIDs = append(r.SourceIDs, improvedFurySource)
	}
	return nil
}
