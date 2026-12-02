package srd521

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// The isolated Ranger class feature fixture (SRD 5.2.1 PDF pp. 57-61; adapted,
// see Attribution). An entitled Ranger of any level from 1 to 20 projects the
// Ranger spell slots, Extra Attack, Roving, Expertise and a chosen Hunter. It
// casts nothing: Favored Enemy, Weapon Mastery, the Fighting Style, Tireless,
// Nature's Veil, Feral Senses and the Hunter's features are not played. No
// player can reach it, and it grants no creation, advancement or production
// eligibility.
const (
	FeatureRangerSpellcasting = "ranger-spellcasting"
	FeatureDeftExplorer       = "deft-explorer"
	FeatureRoving             = "roving"
	FeatureRangerExpertise    = "ranger-expertise"

	// Hunter is the Ranger subclass.
	Hunter = "hunter"

	rangerSpellcastingSource = prefix + "ranger/spellcasting"
	deftExplorerSource       = prefix + "ranger/deft-explorer"
	rangerExtraAttackSource  = prefix + "ranger/extra-attack"
	rovingSource             = prefix + "ranger/roving"
	rangerExpertiseSource    = prefix + "ranger/expertise"

	// Class levels of the features above.
	deftExplorerLevelMin = 2
	extraAttackLevelMin  = 5
	rovingLevelMin       = 6
	expertiseLevelMin    = 9
	// RovingFeet is the Speed Roving adds while the Ranger wears no Heavy armor.
	RovingFeet = 10
)

//go:embed testdata/character-hunter.json
var hunterCatalogueJSON []byte

// RangerSlots returns the spell slots a Ranger of level has, by slot level 1 to
// 5 (the rest 0): the full caster table at half the Ranger level, rounded up
// (PDF pp. 57-58). A single-class Ranger uses this table; a multiclass
// character combines levels in MulticlassSpellSlots.
func RangerSlots(level int) [9]int {
	if level < 1 || level > 20 {
		return [9]int{}
	}
	return FullCasterSlots((level + 1) / 2)
}

// RangerAttacks is how many attacks the isolated Ranger's Attack action makes
// on its own turn: 2 from level 5 (Extra Attack), otherwise 1. It counts only
// the Attack action. A Bonus Action or Reaction attack is a single attack, and
// the Fighter's and Monk's Extra Attack never add to it (AttacksPerAction takes
// the largest total).
func RangerAttacks(s *CharacterSheet) int {
	if fixtureClassLevel(s, "ranger") >= extraAttackLevelMin && HasFeature(s, FeatureExtraAttack) {
		return 2
	}
	return 1
}

// validRangerExpertise says whether count Expertise skills fit a Ranger of
// level: none before Deft Explorer, at most 1 from level 2, and 0, 1 or 3 from
// level 9, where Expertise adds two to Deft Explorer's one.
func validRangerExpertise(level, count int) bool {
	switch {
	case level < deftExplorerLevelMin:
		return count == 0
	case level < expertiseLevelMin:
		return count <= 1
	}
	return count == 0 || count == 1 || count == 3
}

// validateRangerExpertise checks a Ranger fixture's Expertise: skills it is
// proficient in, each once (the sheet projection checks proficiency and repeats
// too), in a count the class level allows.
func validateRangerExpertise(level int, b *Build) error {
	if !validRangerExpertise(level, len(b.Expertise)) {
		return fmt.Errorf("invalid Ranger expertise")
	}
	return nil
}

func rangerFixture(b *Build, level int) (*FeatureFixture, error) {
	if b == nil || b.Features == nil || b.Class != "ranger" || level < 1 || level > 20 {
		return nil, fmt.Errorf("the isolated Ranger fixture is required")
	}
	return b.Features, nil
}

// ChooseDeftExplorerExpertise records the one Expertise skill Deft Explorer
// gives a Ranger of level 2 or more (PDF p. 59). It must be a skill the Ranger
// is proficient in and has no Expertise in, and it can be taken once. The
// two languages Deft Explorer also gives are not played: Edda has no character
// language table. It changes only b.
func ChooseDeftExplorerExpertise(b *Build, level int, skill string) error {
	if _, err := rangerFixture(b, level); err != nil {
		return err
	}
	switch {
	case level < deftExplorerLevelMin:
		return fmt.Errorf("Deft Explorer needs Ranger level %d", deftExplorerLevelMin)
	case len(b.Expertise) != 0:
		return fmt.Errorf("Deft Explorer's Expertise was already chosen")
	case !slices.Contains(b.Skills, skill):
		return fmt.Errorf("Expertise needs a skill you are proficient in")
	}
	b.Expertise = []string{skill}
	return nil
}

// ChooseRangerExpertise records the two Expertise skills the Expertise feature
// gives a Ranger of level 9 or more. Each must be a proficient skill the Ranger
// has no Expertise in, and the two must differ. It follows Deft Explorer's
// choice and can be taken once, so a skill is never doubled. It changes only b.
func ChooseRangerExpertise(b *Build, level int, skills []string) error {
	if _, err := rangerFixture(b, level); err != nil {
		return err
	}
	switch {
	case level < expertiseLevelMin:
		return fmt.Errorf("Expertise needs Ranger level %d", expertiseLevelMin)
	case len(b.Expertise) != 1:
		return fmt.Errorf("choose Deft Explorer's Expertise first; Expertise is taken once")
	case len(skills) != 2 || skills[0] == skills[1]:
		return fmt.Errorf("choose two distinct skills for Expertise")
	}
	for _, skill := range skills {
		if !slices.Contains(b.Skills, skill) || slices.Contains(b.Expertise, skill) {
			return fmt.Errorf("Expertise needs a proficient skill you have no Expertise in")
		}
	}
	b.Expertise = append(slices.Clone(b.Expertise), skills...)
	return nil
}

// rangerSpeed is the walking Speed of a Ranger of level 6 or more: the 30-foot
// Human fixture Speed and Roving's +10 feet, which applies only while the Ranger
// wears no Heavy armor. The isolated fixture allows no armor, so it always
// applies. A creature at 0 Hit Points is Unconscious and its Speed is 0, which
// also zeroes the Climb and Swim Speeds that equal it.
func rangerSpeed(level, hp int) *Value {
	speed := []Term{term("Walking Speed (Human fixture)", humanSpeedFeet, "species/human")}
	if level >= rovingLevelMin {
		speed = append(speed, Term{Label: "Roving (no Heavy armor)", Value: RovingFeet, SourceID: rovingSource})
	}
	if hp == 0 {
		speed = append(speed, term("Unconscious: Speed is 0", -derived(speed...).Value, "rules-glossary/unconscious"))
	}
	value := derived(speed...)
	return &value
}

// hunterRequirement is the catalogue's Hunter identity predicate: the class-level
// minimum the chosen Hunter needs.
var hunterRequirement = sync.OnceValues(func() (CharacterRequirement, error) {
	catalogue, err := DecodeCharacterCatalogue(strings.NewReader(string(hunterCatalogueJSON)))
	if err != nil {
		return CharacterRequirement{}, err
	}
	for _, r := range catalogue.Records {
		if r.ID == "srd-5.2.1:character/prerequisite/ranger/hunter/identity-level" && r.Requirement != nil {
			return *r.Requirement, nil
		}
	}
	return CharacterRequirement{}, fmt.Errorf("the Hunter identity predicate is missing")
})

// HunterIdentity reports whether the standing is a Ranger who chose the Hunter
// and has Ranger level 3 or more in that class alone (PDF pp. 59 and 61). It
// runs the catalogue's predicate, so total character level and an unchosen
// subclass grant nothing. A standing of another class, or a subclass other than
// "hunter" or "", is an error or false, never a pass.
func HunterIdentity(standing ClassStanding, subclass string) (bool, error) {
	if standing.Class != "ranger" || subclass != Hunter {
		return false, nil
	}
	req, err := hunterRequirement()
	if err != nil {
		return false, err
	}
	return ExecuteRequirement(&req, standing)
}
