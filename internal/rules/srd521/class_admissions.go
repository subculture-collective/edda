package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The level 1 rows of the Cleric, Monk, Paladin and Rogue (SRD 5.2.1 PDF pp.
// 36-38, 49-50, 53-54 and 61-62; adapted, see Attribution), staged beside the
// origin until starting equipment is confirmed.

// ClericAdmission holds the Divine Order (Origin.Order), three cantrips (four
// for a Thaumaturge) and four prepared level 1 spells.
type ClericAdmission struct {
	Origin ClassOrigin `json:"origin"`
	Spells []string    `json:"spells"`
}

// MonkStartingAdmission holds the Monk's skills and its tool (Origin.Tool).
type MonkStartingAdmission struct {
	Origin ClassOrigin `json:"origin"`
}

// PaladinAdmission holds two prepared level 1 spells and two Weapon Mastery
// kinds. A Paladin takes its Fighting Style at level 2.
type PaladinAdmission struct {
	Origin    ClassOrigin `json:"origin"`
	Spells    []string    `json:"spells"`
	Masteries []string    `json:"masteries"`
}

// RogueAdmission holds two Expertise skills, the language the Rogue knows
// besides Thieves' Cant, and two Weapon Mastery kinds.
type RogueAdmission struct {
	Origin    ClassOrigin `json:"origin"`
	Expertise []string    `json:"expertise"`
	Language  string      `json:"language"`
	Masteries []string    `json:"masteries"`
}

// startingArmorClass is the Armor Class a new class record binds: 10 plus the
// Dexterity modifier, as its starting equipment is not worn yet.
func startingArmorClass(abilities map[string]int) int {
	return 10 + abilityModifier(abilities["dexterity"])
}

// admitted reports a staged class admission.
func (f *CreationChoiceFixture) admitted() bool { return f.admissions() > 0 }

func (f *CreationChoiceFixture) admissions() int {
	if f == nil {
		return 0
	}
	n := 0
	for _, staged := range []bool{f.BarbarianAdmission != nil, f.BardAdmission != nil, f.ClericAdmission != nil, f.DruidAdmission != nil, f.FighterAdmission != nil, f.MonkAdmission != nil, f.PaladinAdmission != nil, f.RangerAdmission != nil, f.RogueAdmission != nil, f.SorcererAdmission != nil, f.WarlockAdmission != nil, f.WizardAdmission != nil} {
		if staged {
			n++
		}
	}
	return n
}

// Admitted reports a staged class admission, which confirming starting
// equipment turns into the level 1 character.
func (f *CreationChoiceFixture) Admitted() bool { return f.admitted() }

// validAdmission reports exactly one staged admission whose choices are lawful
// on b.
func (f *CreationChoiceFixture) validAdmission(b *Build, level int) bool {
	if f.admissions() != 1 {
		return false
	}
	switch {
	case f.BarbarianAdmission != nil:
		return f.validBarbarianAdmission(b, level)
	case f.BardAdmission != nil:
		return f.validBardAdmission(b, level)
	case f.ClericAdmission != nil:
		return f.validClericAdmission(b, level)
	case f.DruidAdmission != nil:
		return f.validDruidAdmission(b, level)
	case f.FighterAdmission != nil:
		return f.validFighterAdmission(b, level)
	case f.MonkAdmission != nil:
		return f.validMonkAdmission(b, level)
	case f.PaladinAdmission != nil:
		return f.validPaladinAdmission(b, level)
	case f.RangerAdmission != nil:
		return f.validRangerAdmission(b, level)
	case f.RogueAdmission != nil:
		return f.validRogueAdmission(b, level)
	case f.SorcererAdmission != nil:
		return f.validSorcererAdmission(b, level)
	case f.WarlockAdmission != nil:
		return f.validWarlockAdmission(b, level)
	}
	return f.validWizardAdmission(b, level)
}

func (f *CreationChoiceFixture) validClericAdmission(b *Build, level int) bool {
	a := f.ClericAdmission
	if a == nil || a.Origin.Class != "cleric" || !f.validAdmissionOrigin(b, level, a.Origin) {
		return false
	}
	want := ClericCantrips(1)
	if a.Origin.Order == DivineOrderThaumaturge {
		want++
	}
	cantrips, prepared := 0, 0
	for i, id := range a.Spells {
		spell, _ := ClericListSpell(id)
		if _, castable := CohortSpellByID(id); !castable || slices.Contains(a.Spells[:i], id) || clericChoosable(id, 1, nil, spell.Level == 0) != nil {
			return false
		}
		if spell.Level == 0 {
			cantrips++
		} else {
			prepared++
		}
	}
	return cantrips == want && prepared == ClericPreparedCount(1)
}

func (f *CreationChoiceFixture) validMonkAdmission(b *Build, level int) bool {
	a := f.MonkAdmission
	return a != nil && a.Origin.Class == "monk" && a.Origin.Tool == f.Tool && f.validAdmissionOrigin(b, level, a.Origin)
}

func (f *CreationChoiceFixture) validPaladinAdmission(b *Build, level int) bool {
	a := f.PaladinAdmission
	if a == nil || a.Origin.Class != "paladin" || !f.validAdmissionOrigin(b, level, a.Origin) ||
		len(a.Spells) != PaladinPreparedCount(1) || !correctMasteryKinds(a.Masteries, PaladinMasteryWeapons(), 2) {
		return false
	}
	candidate := &Build{Class: "paladin", Armor: "none", Abilities: b.Abilities, HitDice: 1, Features: &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true}, Casting: a.casting()}
	candidate.Casting.SpellCohort.Spells = nil
	for _, id := range a.Spells {
		if paladinChoosable(candidate, 1, id) != nil {
			return false
		}
		candidate.Casting.SpellCohort.Spells = append(candidate.Casting.SpellCohort.Spells, id)
	}
	return true
}

func (f *CreationChoiceFixture) validRogueAdmission(b *Build, level int) bool {
	a := f.RogueAdmission
	if a == nil || a.Origin.Class != "rogue" || !f.validAdmissionOrigin(b, level, a.Origin) || ValidateRogueMastery(a.Masteries) != nil {
		return false
	}
	_, _, err := f.rogueFeatures(b)
	return err == nil
}

// rogueFeatures applies the Rogue's own Expertise and language rules.
func (f *CreationChoiceFixture) rogueFeatures(b *Build) (*FeatureFixture, []string, error) {
	a := f.RogueAdmission
	next := &Build{Class: "rogue", Skills: b.Skills, Features: &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, ArmorClass: startingArmorClass(b.Abilities)}}
	if err := ChooseRogueExpertise(next, 1, a.Expertise); err != nil {
		return nil, nil, err
	}
	known := make([]string, 0, len(f.Origin.Languages))
	for _, l := range f.Origin.Languages {
		known = append(known, l.Language)
	}
	if _, err := ChooseRogueLanguage(next, 1, a.Language, known); err != nil {
		return nil, nil, err
	}
	return next.Features, next.Expertise, nil
}

func (a *PaladinAdmission) casting() *CastingBuild {
	return &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: PaladinCastProfile, Entitled: true, Spells: slices.Clone(a.Spells)}}
}

// ClericFeatureFixture returns the Cleric's level 1 features and casting state.
func (f *CreationChoiceFixture) ClericFeatureFixture(b *Build, level int) (*FeatureFixture, *CastingBuild, error) {
	if !f.validClericAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, nil, fmt.Errorf("a complete authorized Cleric admission is required")
	}
	a := f.ClericAdmission
	return &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, ArmorClass: startingArmorClass(b.Abilities), DivineOrder: a.Origin.Order},
		&CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: ClericCastProfile, Entitled: true, Spells: slices.Clone(a.Spells)}}, nil
}

// MonkFeatureFixture returns the Monk's own level 1 record.
func (f *CreationChoiceFixture) MonkFeatureFixture(b *Build, level int) (*MonkFixture, error) {
	if !f.validMonkAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, fmt.Errorf("a complete authorized Monk admission is required")
	}
	return &MonkFixture{Profile: MonkFixtureProfile, Entitled: true}, nil
}

// PaladinFeatureFixture returns the Paladin's level 1 features and casting
// state.
func (f *CreationChoiceFixture) PaladinFeatureFixture(b *Build, level int) (*FeatureFixture, *CastingBuild, error) {
	if !f.validPaladinAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, nil, fmt.Errorf("a complete authorized Paladin admission is required")
	}
	return &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, ArmorClass: startingArmorClass(b.Abilities)}, f.PaladinAdmission.casting(), nil
}

// RogueFeatureFixture returns the Rogue's level 1 features and its Expertise.
func (f *CreationChoiceFixture) RogueFeatureFixture(b *Build, level int) (*FeatureFixture, []string, error) {
	if !f.validRogueAdmission(b, level) || !f.admissionOriginComplete(b.Abilities) {
		return nil, nil, fmt.Errorf("a complete authorized Rogue admission is required")
	}
	return f.rogueFeatures(b)
}

// AdmissionSummary names the class choices a staged Cleric, Monk, Paladin or
// Rogue confirms with its starting equipment, or "".
func (f *CreationChoiceFixture) AdmissionSummary() string {
	list := func(ids []string) string { return strings.Join(ids, ", ") }
	switch {
	case f == nil:
	case f.ClericAdmission != nil:
		a := f.ClericAdmission
		return fmt.Sprintf("Cleric class skills: %s; Divine Order: %s; spells: %s", list(a.Origin.ClassSkills), a.Origin.Order, list(a.Spells))
	case f.MonkAdmission != nil:
		a := f.MonkAdmission
		return fmt.Sprintf("Monk class skills: %s; tool: %s", list(a.Origin.ClassSkills), toolName(a.Origin.Tool))
	case f.PaladinAdmission != nil:
		a := f.PaladinAdmission
		return fmt.Sprintf("Paladin class skills: %s; Weapon Mastery: %s; prepared spells: %s", list(a.Origin.ClassSkills), list(a.Masteries), list(a.Spells))
	case f.RogueAdmission != nil:
		a := f.RogueAdmission
		return fmt.Sprintf("Rogue class skills: %s; Expertise: %s; languages: %s and %s; Weapon Mastery: %s", list(a.Origin.ClassSkills), list(a.Expertise), ThievesCant, a.Language, list(a.Masteries))
	}
	return ""
}
