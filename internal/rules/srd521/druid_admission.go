package srd521

import (
	"fmt"
	"slices"
)

const DruidLevelOneSource = "srd-5.2.1:character/level/druid/1"

// DruidAdmission records source-bound level-one choices staged on the same
// explicitly entitled origin fixture as other isolated class admissions.
type DruidAdmission struct {
	Origin ClassOrigin `json:"origin"`
	Spells []string    `json:"spells"`
}

func (f *CreationChoiceFixture) validDruidAdmission(b *Build, level int) bool {
	if f == nil || f.DruidAdmission == nil || f.BarbarianAdmission != nil || f.FighterAdmission != nil ||
		f.BardAdmission != nil || f.SorcererAdmission != nil || f.WizardAdmission != nil {
		return false
	}
	a := f.DruidAdmission
	if a.Origin.Class != "druid" || !f.validAdmissionOrigin(b, level, a.Origin) || abilityModifier(b.Abilities["dexterity"]) < 0 {
		return false
	}
	count := DruidCantrips(1)
	switch a.Origin.Order {
	case PrimalOrderMagician:
		count++
	case PrimalOrderWarden:
	default:
		return false
	}
	cantrips, prepared := 0, 0
	for i, id := range a.Spells {
		spell, exists := DruidListSpell(id)
		if !exists || slices.Contains(a.Spells[:i], id) || druidChoosable(id, 1, []string{SpeakWithAnimalsSpell}, spell.Level == 0) != nil {
			return false
		}
		if spell.Level == 0 {
			cantrips++
		} else {
			prepared++
		}
	}
	return count == cantrips && prepared == DruidPreparedCount(1)
}

func (f *CreationChoiceFixture) DruidFeatureFixture(b *Build, level int) (*FeatureFixture, *CastingBuild, error) {
	if !f.validDruidAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, nil, fmt.Errorf("a complete authorized Druid admission is required")
	}
	a := f.DruidAdmission
	// Starting items are owned, not held; the grant never infers focus in hand.
	return &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, ArmorClass: 10 + abilityModifier(b.Abilities["dexterity"]), PrimalOrder: a.Origin.Order},
		&CastingBuild{Verbal: true, Somatic: true, SpellCohort: &SpellCohortFixture{Profile: DruidCastProfile, Entitled: true, Spells: slices.Clone(a.Spells)}}, nil
}
