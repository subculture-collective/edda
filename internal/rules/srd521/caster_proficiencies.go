package srd521

import (
	"fmt"
	"slices"
)

// First-character Sorcerer and Wizard proficiencies (SRD 5.2.1 PDF pp. 64 and
// 77; adapted, see Attribution). Like the Barbarian's
// (barbarian_proficiencies.go) they preview one complete entry and record where
// each skill comes from. Nothing stores a character, creates a class entry or
// grants class eligibility. A later class entry gets none of these grants.

type casterTraits struct {
	label, primary string
	saves          []string
	skills         []string
}

var casterClassTraits = map[string]casterTraits{
	"sorcerer": {"Sorcerer", "charisma", []string{"constitution", "charisma"}, []string{"arcana", "deception", "insight", "intimidation", "persuasion", "religion"}},
	"wizard":   {"Wizard", "intelligence", []string{"intelligence", "wisdom"}, []string{"arcana", "history", "insight", "investigation", "medicine", "nature", "religion"}},
}

const casterSkillChoices = 2

// ClassEntryGrants is what a first-character Sorcerer or Wizard entry grants.
type ClassEntryGrants struct {
	Class          string `json:"class"`
	PrimaryAbility string `json:"primary_ability"`
	// Saves, Weapons and ArmorTraining are the fixed grants; ArmorTraining is
	// always empty.
	Saves         []string          `json:"saves"`
	Weapons       []string          `json:"weapons"`
	ArmorTraining []string          `json:"armor_training"`
	Skills        []SkillProvenance `json:"skills"`
}

// PreviewCasterEntry validates a Sorcerer or Wizard first-character entry:
// exactly two distinct class skills, none already held (known). A later class
// entry (firstCharacter false) is refused, since it grants no saving throw,
// weapon, armor or skill proficiency.
func PreviewCasterEntry(class string, firstCharacter bool, chosen, known []string) (*ClassEntryGrants, error) {
	traits, ok := casterClassTraits[class]
	if !ok {
		return nil, fmt.Errorf("only the Sorcerer and Wizard entries are previewed here")
	}
	if !firstCharacter {
		return nil, fmt.Errorf("a later %s entry grants no saving throw, weapon, armor or skill proficiency", traits.label)
	}
	if len(chosen) != casterSkillChoices {
		return nil, fmt.Errorf("a %s chooses exactly %d class skills", traits.label, casterSkillChoices)
	}
	out := &ClassEntryGrants{Class: class, PrimaryAbility: traits.primary, Saves: slices.Clone(traits.saves), Weapons: []string{"simple"}, ArmorTraining: []string{}}
	for i, skill := range chosen {
		if !slices.Contains(traits.skills, skill) || slices.Contains(chosen[:i], skill) || slices.Contains(known, skill) {
			return nil, fmt.Errorf("%q is not a new %s class skill", skill, traits.label)
		}
		out.Skills = append(out.Skills, SkillProvenance{skill, SkillFromClass, prefix + class + "/core-traits"})
	}
	return out, nil
}
