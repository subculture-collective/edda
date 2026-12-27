package srd521

import (
	"fmt"
	"slices"
)

// Bard Expertise and the College of Lore's Bonus Proficiencies (SRD 5.2.1 PDF
// pp. 32 and 35; adapted, see Attribution), on a Bard class feature
// fixture. Expertise doubles the Proficiency Bonus for two skills the Bard is
// proficient in from Bard level 2, and for two more from level 9. A College of
// Lore Bard of level 3 or more gains proficiency in three skills of its
// choice. The choices are recorded on the build: Expertise in b.Expertise and
// the three skills in features.lore_skills, apart from the Bard's other
// skills, so each proficiency keeps one source and adds the bonus once. No
// player can reach the fixture.
const (
	FeatureBardExpertise = "bard-expertise"
	// FeatureLoreProficiencies is the College of Lore's Bonus Proficiencies.
	FeatureLoreProficiencies = "lore-bonus-proficiencies"
	// SkillFromSubclass is the provenance of a subclass's skill proficiency.
	SkillFromSubclass = "subclass"
	// LoreBonusSkills is how many skills Bonus Proficiencies gives.
	LoreBonusSkills = 3

	bardExpertiseSource      = prefix + "bard/expertise"
	loreProficienciesSource  = prefix + "bard/college-of-lore/bonus-proficiencies"
	bardExpertiseLevel       = 2
	bardMoreExpertiseLevel   = 9
	bardExpertisePerFeature  = 2
	loreProficienciesLevel   = subclassLevel
	loreProficiencyTermLabel = "College of Lore Bonus Proficiencies"
)

// BardExpertiseRecommended are the skills the source suggests for Expertise
// when the Bard is proficient in them. It is advice only: any proficient skill
// qualifies.
var BardExpertiseRecommended = []string{"performance", "persuasion"}

// bardExpertiseFits says whether count Expertise skills fit a Bard of level:
// none before level 2, 0 or 2 from level 2, and 0, 2 or 4 from level 9.
func bardExpertiseFits(level, count int) bool {
	switch {
	case level < bardExpertiseLevel:
		return count == 0
	case level < bardMoreExpertiseLevel:
		return count == 0 || count == bardExpertisePerFeature
	}
	return count == 0 || count == bardExpertisePerFeature || count == 2*bardExpertisePerFeature
}

// validateBardSkills checks the Bard fixture's Expertise count and Lore
// skills. The sheet projection checks proficiency, repeats and unknown skills.
func validateBardSkills(level int, b *Build) error {
	f := b.Features
	if b.Class != "bard" {
		if len(f.LoreSkills) != 0 {
			return fmt.Errorf("only a College of Lore Bard has Bonus Proficiencies")
		}
		return nil
	}
	if !bardExpertiseFits(level, len(b.Expertise)) {
		return fmt.Errorf("invalid Bard expertise")
	}
	if len(f.LoreSkills) != 0 && (f.Subclass != CollegeOfLore || level < loreProficienciesLevel || len(f.LoreSkills) != LoreBonusSkills) {
		return fmt.Errorf("invalid College of Lore Bonus Proficiencies")
	}
	return nil
}

// bardFixture checks that b is a Bard class feature fixture.
func bardFixture(b *Build, level int) error {
	if b == nil || b.Features == nil || !b.Is("bard") || level < 1 || level > 20 {
		return fmt.Errorf("a Bard is required")
	}
	return nil
}

// bardProficient reports a skill the Bard is proficient in, from its own
// skills or from Bonus Proficiencies.
func bardProficient(b *Build, skill string) bool {
	return slices.Contains(b.Skills, skill) || slices.Contains(b.Features.LoreSkills, skill)
}

// ChooseBardExpertise records two Expertise skills: the first two from Bard
// level 2, the next two from level 9. Each must be a skill the Bard is
// proficient in and has no Expertise in, and the two must differ, so no skill
// is ever doubled twice. It changes only b.
func ChooseBardExpertise(b *Build, level int, skills []string) error {
	if err := bardFixture(b, level); err != nil {
		return err
	}
	open := 0
	for skill := range skillAbilities {
		if bardProficient(b, skill) && !b.expert(skill) {
			open++
		}
	}
	count := b.expertise(bardExpertisePerFeature, open)
	switch {
	case len(b.Expertise) == 0 && level < bardExpertiseLevel:
		return fmt.Errorf("Expertise needs Bard level %d", bardExpertiseLevel)
	case len(b.Expertise) == bardExpertisePerFeature && level < bardMoreExpertiseLevel:
		return fmt.Errorf("two more Expertise skills need Bard level %d", bardMoreExpertiseLevel)
	case len(b.Expertise) >= 2*bardExpertisePerFeature || b.part == nil && len(b.Expertise)%bardExpertisePerFeature != 0:
		return fmt.Errorf("every Bard Expertise skill was already chosen")
	case len(skills) != count || count > 1 && skills[0] == skills[1]:
		return fmt.Errorf("choose two distinct skills for Expertise")
	}
	for _, skill := range skills {
		if !bardProficient(b, skill) || b.expert(skill) {
			return fmt.Errorf("Expertise needs a proficient skill you have no Expertise in")
		}
	}
	b.Expertise = append(slices.Clone(b.Expertise), skills...)
	return nil
}

// ChooseLoreBonusSkills records the three skills a College of Lore Bard of
// level 3 or more gains proficiency in, once. Each must be a known skill the
// Bard is not already proficient in: the source has no rule that replaces a
// duplicate, so one is refused, never counted twice. It returns each skill's
// provenance and changes only b.
func ChooseLoreBonusSkills(b *Build, level int, skills []string) ([]SkillProvenance, error) {
	if err := bardFixture(b, level); err != nil {
		return nil, err
	}
	switch {
	case b.subclassOf("bard") != CollegeOfLore || level < loreProficienciesLevel:
		return nil, fmt.Errorf("Bonus Proficiencies needs a College of Lore Bard of level %d", loreProficienciesLevel)
	case len(b.Features.LoreSkills) != 0:
		return nil, fmt.Errorf("Bonus Proficiencies was already chosen")
	case len(skills) != LoreBonusSkills:
		return nil, fmt.Errorf("choose exactly %d skills", LoreBonusSkills)
	}
	provenance := make([]SkillProvenance, 0, len(skills))
	for i, skill := range skills {
		if _, ok := skillAbilities[skill]; !ok {
			return nil, fmt.Errorf("unknown skill %q", skill)
		}
		if bardProficient(b, skill) || slices.Contains(skills[:i], skill) {
			return nil, fmt.Errorf("duplicate skill proficiency %q", skill)
		}
		provenance = append(provenance, SkillProvenance{skill, SkillFromSubclass, loreProficienciesSource})
	}
	b.Features.LoreSkills = slices.Clone(skills)
	return provenance, nil
}

// withLoreSkills is the build whose skills include the Lore Bard's Bonus
// Proficiencies, for the ability projection; b is unchanged.
func withLoreSkills(b *Build) *Build {
	if b.Features == nil || len(b.Features.LoreSkills) == 0 {
		return b
	}
	c := *b
	c.Skills = append(slices.Clone(b.Skills), b.Features.LoreSkills...)
	return &c
}

// labelLoreSkills names Bonus Proficiencies as the source of each Lore skill's
// proficiency term. An Expertise term is left as it is.
func labelLoreSkills(sheet *CharacterSheet, b *Build) {
	for _, skill := range b.Features.LoreSkills {
		value := sheet.Skills[skill]
		terms := slices.Clone(value.Derivation)
		for i, t := range terms {
			if t.SourceID == prefix+"character/skill-proficiencies" {
				terms[i] = Term{Label: loreProficiencyTermLabel, Value: t.Value, SourceID: loreProficienciesSource}
			}
		}
		sheet.Skills[skill] = derived(terms...)
	}
}
