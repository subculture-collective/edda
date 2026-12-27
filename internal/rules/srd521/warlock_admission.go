package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// WarlockStartingChoices contains only user-selectable first-level options.
type WarlockStartingChoices struct {
	Alignment   string   `json:"alignment"`
	ClassSkills []string `json:"class_skills"`
	Invocation  string   `json:"invocation"`
	Cantrips    []string `json:"cantrips"`
	Prepared    []string `json:"prepared"`
}

type WarlockAdmission struct {
	Origin ClassOrigin `json:"origin"`
	WarlockStartingChoices
}

func (a *WarlockAdmission) native(scores map[string]int) (*FeatureFixture, *CastingBuild, error) {
	if len(a.Cantrips) != 2 || len(a.Prepared) != 2 {
		return nil, nil, fmt.Errorf("invalid number of level-one Warlock spell choices")
	}
	if _, err := WarlockCreationGrants(a.Origin); err != nil {
		return nil, nil, err
	}
	return warlockFirstLevel(scores, a.Invocation, a.Cantrips, a.Prepared)
}

// warlockFirstLevel is the record of a level 1 Warlock with these choices.
func warlockFirstLevel(scores map[string]int, invocation string, cantrips, prepared []string) (*FeatureFixture, *CastingBuild, error) {
	f := &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true}
	c := &CastingBuild{Verbal: true, Somatic: true, SpellCohort: &SpellCohortFixture{Profile: WarlockCastProfile, Entitled: true}}
	candidate := &Build{Class: "warlock", Armor: "none", Abilities: scores, HitDice: 1, Features: f, Casting: c}
	for _, group := range []struct {
		verb string
		ids  []string
	}{{"invocation", []string{invocation}}, {"cantrip", cantrips}, {"spell", prepared}} {
		for _, id := range group.ids {
			next, _, err := ApplyWarlockChoice(candidate, 1, group.verb+"/"+id)
			if err != nil {
				return nil, nil, err
			}
			candidate = next
		}
	}
	return candidate.Features, candidate.Casting, nil
}

func (f *CreationChoiceFixture) validWarlockAdmission(b *Build, level int) bool {
	if f.WarlockAdmission == nil || f.WarlockAdmission.Origin.Class != "warlock" || !f.validAdmissionOrigin(b, level, f.WarlockAdmission.Origin) {
		return false
	}
	a := f.WarlockAdmission
	_, _, err := a.native(b.Abilities)
	return err == nil
}

func (f *CreationChoiceFixture) WarlockFeatureFixture(b *Build, level int) (*FeatureFixture, *CastingBuild, error) {
	if !f.validWarlockAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, nil, fmt.Errorf("the Warlock’s level 1 choices are not complete")
	}
	return f.WarlockAdmission.native(b.Abilities)
}

const WarlockScholarsPackSource = "srd-5.2.1:content/items/scholars-pack/variant/standard"

func WarlockExpandedStartingEquipment(pack EquipmentPackage) EquipmentPackage {
	if pack.ID != EquipmentPackageA {
		return pack
	}
	manifest := PackFor(EquipmentIdentityForSlug("scholars-pack"))
	if manifest == nil {
		return EquipmentPackage{}
	}
	pack.Items = slices.DeleteFunc(slices.Clone(pack.Items), func(i EquipmentGrant) bool { return i.ID == "scholars-pack" })
	for _, part := range manifest.Contents {
		pack.Items = append(pack.Items, grant(part.Item, part.Name, "misc", part.Quantity))
	}
	return pack
}

func WarlockAdmissionSummary(a *WarlockAdmission) string {
	return "Warlock class skills: " + strings.Join(a.Origin.ClassSkills, ", ") + "; invocation: " + a.Invocation + "; cantrips: " + strings.Join(a.Cantrips, ", ") + "; prepared spells: " + strings.Join(a.Prepared, ", ")
}
