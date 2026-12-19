package srd521

import (
	"slices"
	"testing"
)

func wizardAdmissionOrigin(t *testing.T) OriginRecord {
	t.Helper()
	history := []LanguageStep{{Language: "Dwarvish"}, {Language: "Elvish"}}
	languages, complete, err := CreationLanguages(history)
	if err != nil || !complete {
		t.Fatal(err, complete)
	}
	return OriginRecord{Version: "5.2.1", Background: "soldier", Alignment: "Neutral", Method: "standard", Assigned: []int{15, 14, 13, 12, 10, 8}, Adjustment: map[string]int{"strength": 2, "dexterity": 1}, History: history, Languages: languages}
}

func wizardAdmission() *WizardAdmission {
	book := slices.Clone(WizardBookRecommendations)
	return &WizardAdmission{
		Origin:   ClassOrigin{Class: "wizard", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"arcana", "nature"}},
		Cantrips: []string{FireBoltSpell, RayOfFrostSpell, ShockingGraspSpell},
		Book:     book,
		Prepared: slices.Clone(book[:WizardPreparedCount(1)]),
	}
}

func TestWizardLevelOneAdmission(t *testing.T) {
	origin := wizardAdmissionOrigin(t)
	b := creationBuild("wizard")
	var err error
	b.Abilities, err = origin.FinalScores()
	if err != nil {
		t.Fatal(err)
	}
	a := wizardAdmission()
	f := b.CreationChoices
	f.Origin, f.WizardAdmission = &origin, a
	provenance, err := PreviewClassOrigin(a.Origin)
	if err != nil {
		t.Fatal(err)
	}
	b.Skills = nil
	for _, skill := range provenance.Skills {
		b.Skills = append(b.Skills, skill.Skill)
	}
	v := creationVitals{level: 1, hp: 6 + abilityModifier(b.Abilities["constitution"])}
	sheet, err := projectCreation(b, v)
	if err != nil || len(sheet.CreationChoices) != 2 {
		t.Fatalf("starting packages: %v %+v", err, sheet)
	}
	features, casting, err := f.WizardFeatureFixture(&b, 1)
	if err != nil || !features.Entitled || !features.WizardTraining || features.Spellbook == nil || !slices.Equal(features.Spellbook.Prepared, a.Prepared) || casting.Focus || casting.SpellCohort == nil || len(casting.SpellCohort.Spells) != 0 {
		t.Fatalf("admission: %v %+v %+v", err, features, casting)
	}
	admitted := b
	admitted.CreationChoices, admitted.Features, admitted.Casting = nil, features, casting
	casting.Focus = true
	if err := validateArcaneCasting(&admitted, 1); err == nil {
		t.Fatal("saved focus flag bypassed the admitted Wizard's inventory")
	}

	for _, mutate := range []func(*WizardAdmission){
		func(a *WizardAdmission) { a.Cantrips[0] = "sacred-flame" },
		func(a *WizardAdmission) { a.Book[0] = "fireball" },
		func(a *WizardAdmission) { a.Prepared[0] = "shield" },
		func(a *WizardAdmission) { a.Prepared = a.Prepared[:3] },
	} {
		candidate := *a
		candidate.Cantrips, candidate.Book, candidate.Prepared = slices.Clone(a.Cantrips), slices.Clone(a.Book), slices.Clone(a.Prepared)
		mutate(&candidate)
		f.WizardAdmission = &candidate
		if f.validWizardAdmission(&b, 1) {
			t.Fatalf("invalid Wizard admission accepted: %+v", candidate)
		}
	}
	f.WizardAdmission = a
}
