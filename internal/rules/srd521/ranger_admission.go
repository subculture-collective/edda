package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// RangerAdmission is the isolated level-one Ranger row (SRD 5.2.1 PDF pp.
// 57-58): two prepared level 1 Ranger spells besides the always-prepared
// Hunter's Mark, and two Weapon Mastery kinds.
type RangerAdmission struct {
	Origin    ClassOrigin `json:"origin"`
	Spells    []string    `json:"spells"`
	Masteries []string    `json:"masteries"`
}

func (f *CreationChoiceFixture) validRangerAdmission(b *Build, level int) bool {
	a := f.RangerAdmission
	return a != nil && a.Origin.Class == "ranger" && f.validAdmissionOrigin(b, level, a.Origin) &&
		validRangerEntry(MulticlassEntry{Masteries: a.Masteries, RangerSpells: a.Spells})
}

// RangerFeatureFixture returns the Ranger's level 1 features and Wisdom
// casting state, with the chosen spells prepared.
func (f *CreationChoiceFixture) RangerFeatureFixture(b *Build, level int) (*FeatureFixture, *CastingBuild, error) {
	if !f.validRangerAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, nil, fmt.Errorf("a complete authorized Ranger admission is required")
	}
	return &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, ArmorClass: 10 + abilityModifier(b.Abilities["dexterity"])},
		&CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: RangerCastProfile, Entitled: true, Spells: slices.Clone(f.RangerAdmission.Spells)}}, nil
}

// RangerAdmissionSummary names the level 1 choices an admission confirms.
func RangerAdmissionSummary(a *RangerAdmission) string {
	return "Ranger class skills: " + strings.Join(a.Origin.ClassSkills, ", ") + "; Weapon Mastery: " + strings.Join(a.Masteries, ", ") + "; prepared spells: " + strings.Join(a.Spells, ", ") + " (Hunter's Mark is always prepared)"
}
