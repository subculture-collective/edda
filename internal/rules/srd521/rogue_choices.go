package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The Rogue's first-level choices (SRD 5.2.1 PDF pp. 61-62 and 18; adapted, see
// Attribution), on a Rogue class feature fixture: Expertise in two
// proficient skills at level 1 and two more at level 6, Thieves' Cant with one
// more language of the Rogue's choice, and Weapon Mastery with two kinds of
// weapon. The choices are recorded on the build: Expertise in b.Expertise, the
// language in features.language, and the weapons as the character's Weapon
// Mastery choices (stats.srd521_creation.weapon_mastery, which
// WeaponMastery reads). No player can reach the fixture.
const (
	FeatureRogueExpertise = "rogue-expertise"
	FeatureThievesCant    = "thieves-cant"
	FeatureWeaponMastery  = "weapon-mastery"

	// LanguageFromClass is the provenance of a language a class gives.
	LanguageFromClass = "class"
	// ThievesCant is the language every Rogue knows.
	ThievesCant = "Thieves’ Cant"

	rogueExpertiseSource = prefix + "rogue/expertise"
	thievesCantSource    = prefix + "rogue/thieves-cant"
	rogueMasterySource   = prefix + "rogue/weapon-mastery"
	languageTableSource  = "srd-5.2.1:mechanic/languages/character-creation-tables"

	rogueExpertiseLevel     = 1
	rogueMoreExpertiseLevel = 6
	rogueExpertisePerLevel  = 2
	// RogueMasteryKinds is how many kinds of weapon the Rogue masters.
	RogueMasteryKinds = 2
)

// RogueExpertiseRecommended are the skills the source suggests for Expertise
// when the Rogue is proficient in them. It is advice only.
var RogueExpertiseRecommended = []string{"sleight-of-hand", "stealth"}

// StandardLanguages and RareLanguages are the character creation language
// tables (PDF p. 20). Common is always known and is never a choice.
var (
	StandardLanguages = []string{"Common", "Common Sign Language", "Draconic", "Dwarvish", "Elvish", "Giant", "Gnomish", "Goblin", "Halfling", "Orc"}
	RareLanguages     = []string{"Abyssal", "Celestial", "Deep Speech", "Druidic", "Infernal", "Primordial", "Sylvan", ThievesCant, "Undercommon"}
)

// LanguageProvenance is one language and where it came from, so a language a
// background or species also gives keeps its own source.
type LanguageProvenance struct {
	Language string `json:"language"`
	Source   string `json:"source"`
	SourceID string `json:"source_id"`
}

// rogueExpertiseFits says whether count Expertise skills fit a Rogue of level:
// 0 or 2 before level 6, and 0, 2 or 4 from it.
func rogueExpertiseFits(level, count int) bool {
	switch {
	case level < rogueExpertiseLevel:
		return count == 0
	case level < rogueMoreExpertiseLevel:
		return count == 0 || count == rogueExpertisePerLevel
	}
	return count == 0 || count == rogueExpertisePerLevel || count == 2*rogueExpertisePerLevel
}

// validateRogueFields checks the Rogue fixture's Expertise count and language;
// the sheet projection checks proficiency, repeats and unknown skills.
func validateRogueFields(level int, b *Build) error {
	f := b.Features
	if b.Class != "rogue" {
		if f.Language != "" {
			return fmt.Errorf("only a Rogue chooses a Thieves’ Cant language")
		}
		return nil
	}
	if !rogueExpertiseFits(level, len(b.Expertise)) {
		return fmt.Errorf("invalid Rogue expertise")
	}
	if f.Language != "" && !knownLanguage(f.Language) {
		return fmt.Errorf("invalid Rogue language")
	}
	return nil
}

func rogueFixture(b *Build, level int) error {
	if b == nil || b.Features == nil || b.Class != "rogue" || level < 1 || level > 20 {
		return fmt.Errorf("a Rogue is required")
	}
	return nil
}

// ChooseRogueExpertise records two Expertise skills: the first two at Rogue
// level 1, the next two from level 6. Each must be a skill the Rogue is
// proficient in and has no Expertise in, and the two must differ. A tool, an
// unproficient skill, a third choice and a second pair before level 6 are
// refused. It changes only b.
func ChooseRogueExpertise(b *Build, level int, skills []string) error {
	if err := rogueFixture(b, level); err != nil {
		return err
	}
	switch {
	case len(b.Expertise) == rogueExpertisePerLevel && level < rogueMoreExpertiseLevel:
		return fmt.Errorf("two more Expertise skills need Rogue level %d", rogueMoreExpertiseLevel)
	case len(b.Expertise) >= 2*rogueExpertisePerLevel || len(b.Expertise)%rogueExpertisePerLevel != 0:
		return fmt.Errorf("every Rogue Expertise skill was already chosen")
	case len(skills) != rogueExpertisePerLevel || skills[0] == skills[1]:
		return fmt.Errorf("choose two distinct skills for Expertise")
	}
	for _, skill := range skills {
		if _, ok := skillAbilities[skill]; !ok || !slices.Contains(b.Skills, skill) || slices.Contains(b.Expertise, skill) {
			return fmt.Errorf("Expertise needs a proficient skill you have no Expertise in")
		}
	}
	b.Expertise = append(slices.Clone(b.Expertise), skills...)
	return nil
}

func knownLanguage(language string) bool {
	return slices.Contains(StandardLanguages, language) || slices.Contains(RareLanguages, language)
}

// ChooseRogueLanguage records the one language a Rogue knows besides Thieves’
// Cant, once. It must come from the standard or rare language table, differ
// from Thieves’ Cant and from every language the character already knows
// (known, which includes Common). It returns both grants with their own
// provenance and changes only b.
func ChooseRogueLanguage(b *Build, level int, language string, known []string) ([]LanguageProvenance, error) {
	if err := rogueFixture(b, level); err != nil {
		return nil, err
	}
	switch {
	case b.Features.Language != "":
		return nil, fmt.Errorf("the Rogue's language was already chosen")
	case !knownLanguage(language):
		return nil, fmt.Errorf("choose a language from the standard or rare language table")
	case language == ThievesCant || language == "Common" || slices.Contains(known, language):
		return nil, fmt.Errorf("duplicate language %q", language)
	}
	b.Features.Language = language
	return RogueLanguages(language), nil
}

// RogueLanguages are the languages a Rogue's class grants: Thieves’ Cant and
// the chosen one, each with the class as its source.
func RogueLanguages(chosen string) []LanguageProvenance {
	out := []LanguageProvenance{{ThievesCant, LanguageFromClass, thievesCantSource}}
	if chosen != "" {
		out = append(out, LanguageProvenance{chosen, LanguageFromClass, languageTableSource})
	}
	return out
}

// rogueMasteryWeapon returns the weapon a Weapon Mastery choice names (its
// Weapons table name) when the Rogue can master it: a weapon it is proficient
// with, whose mastery property Edda plays.
func rogueMasteryWeapon(name string) (Weapon, error) {
	LookupWeapon(Dagger) // loads the table
	for _, w := range weaponsTable {
		if w.Name != name {
			continue
		}
		switch {
		case !RogueWeaponProficient(w.ItemWeapon):
			return Weapon{}, fmt.Errorf("%s is not a weapon you are proficient with", name)
		case !playedMasteries[w.Mastery]:
			return Weapon{}, fmt.Errorf("%s has no mastery property Edda plays", name)
		}
		return w, nil
	}
	return Weapon{}, fmt.Errorf("unknown weapon %q", name)
}

// ValidateRogueMastery checks a Rogue's Weapon Mastery choices: exactly two
// different kinds of weapon, each a weapon the Rogue is proficient with. The
// property each gives comes from the Weapons table, not from the name.
func ValidateRogueMastery(choices []string) error {
	if len(choices) != RogueMasteryKinds || choices[0] == choices[1] {
		return fmt.Errorf("choose two different kinds of weapon to master")
	}
	for _, name := range choices {
		if _, err := rogueMasteryWeapon(name); err != nil {
			return err
		}
	}
	return nil
}

// ChooseRogueExpert is the level 6 choice of two more Expertise skills.
const ChooseRogueExpert = "rogue-expertise-choice"

const rogueExpertiseEntryPrefix = "rogue-expertise/"

// projectRogueChoices names what the Rogue chose at level 1 and offers the two
// further Expertise skills from level 6.
func projectRogueChoices(sheet *CharacterSheet, b *Build, level int) {
	name := func(id, label string) {
		if i := slices.IndexFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == id }); i >= 0 {
			sheet.Capabilities[i].Label = label
		}
	}
	if b.Features.Language != "" {
		name(FeatureThievesCant, ThievesCant+" and "+b.Features.Language)
	}
	if len(b.Expertise) == 0 {
		return
	}
	chosen := make([]string, len(b.Expertise))
	for i, skill := range b.Expertise {
		chosen[i] = proficiencyName(skill)
	}
	name(FeatureRogueExpertise, "Expertise ("+strings.Join(chosen, ", ")+")")
	if len(b.Expertise) != rogueExpertisePerLevel || level < rogueMoreExpertiseLevel {
		return
	}
	open := slices.DeleteFunc(slices.Sorted(slices.Values(b.Skills)), func(skill string) bool { return slices.Contains(b.Expertise, skill) })
	for i, first := range open {
		for _, second := range open[i+1:] {
			sheet.CreationChoices = append(sheet.CreationChoices, CreationChoice{Kind: ChooseRogueExpert, EntryID: rogueExpertiseEntryPrefix + first + "/" + second, Label: "Expertise in " + proficiencyName(first) + " and " + proficiencyName(second)})
		}
	}
}

// ResolveRogueExpertise previews the level 6 choice
// rogue-expertise/<skill>/<skill> without writing it, and returns the build it
// would save.
func ResolveRogueExpertise(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
	level := fixtureClassLevel(sheet, "rogue")
	rest, ok := strings.CutPrefix(entry, rogueExpertiseEntryPrefix)
	if !ok || b == nil || b.Class != "rogue" || b.Features == nil || !b.Features.Entitled || len(b.Expertise) != rogueExpertisePerLevel || level < rogueMoreExpertiseLevel {
		return nil, nil, playerError("No Rogue Expertise choice is open.")
	}
	next := *b
	skills := strings.Split(rest, "/")
	if err := ChooseRogueExpertise(&next, level, skills); err != nil {
		return nil, nil, playerError("Choose two different skills you are proficient in and have no Expertise in.")
	}
	reason := "Expertise in " + proficiencyName(skills[0]) + " and " + proficiencyName(skills[1]) + ": your Proficiency Bonus counts twice for them. The choice cannot be changed."
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChooseRogueExpert, Class: "rogue", ClassLevel: level, Choice: entry, Name: "Rogue Expertise", SourceIDs: []string{rogueExpertiseSource}, Reason: reason}, &next, nil
}
