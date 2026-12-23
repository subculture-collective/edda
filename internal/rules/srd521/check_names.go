package srd521

import (
	"maps"
	"slices"
)

// AbilityNames lists the six abilities in sheet order.
func AbilityNames() []string { return slices.Clone(abilityNames) }

// SkillNames lists the eighteen skills alphabetically.
func SkillNames() []string { return slices.Sorted(maps.Keys(skillAbilities)) }

// CheckLabel names one test as the rules write it: "Dexterity (Stealth) check"
// or "Wisdom saving throw".
func CheckLabel(kind, ability, skill string) string {
	if kind == SavingThrow {
		return abilityLabels[ability] + " saving throw"
	}
	if skill == "" {
		return abilityLabels[ability] + " check"
	}
	return abilityLabels[ability] + " (" + proficiencyName(skill) + ") check"
}
