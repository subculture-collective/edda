package srd521

import (
	"fmt"
	"slices"
)

// Barbarian creation skill provenance (SRD 5.2.1 PDF pp. 19-23, 28 and 83-87;
// adapted, see Attribution). It validates one complete combination and records
// where each skill proficiency comes from. It previews only: nothing stores a
// Barbarian, grants class eligibility or applies a species or feat effect.

// Provenance sources of a skill proficiency.
const (
	SkillFromBackground = "background"
	SkillFromSpecies    = "species"
	SkillFromFeat       = "feat"
	SkillFromClass      = "class"
)

// BarbarianClassSkills are the class's skill options; a Barbarian chooses 2
// (PDF p. 28).
var BarbarianClassSkills = []string{"animal-handling", "athletics", "intimidation", "nature", "perception", "survival"}

const barbarianSkillChoices = 2

// originBackground is one background's fixed skills, tool and origin feat.
type originBackground struct {
	skills     [2]string
	tool, feat string
}

// originBackgrounds are the four SRD backgrounds (PDF p. 83). The
// Soldier's tool is a chosen Gaming Set, which this preview does not name.
var originBackgrounds = map[string]originBackground{
	"acolyte":  {[2]string{"insight", "religion"}, "calligraphers-supplies", "magic-initiate/cleric"},
	"criminal": {[2]string{"sleight-of-hand", "stealth"}, "thieves-tools", "alert"},
	"sage":     {[2]string{"arcana", "history"}, "calligraphers-supplies", "magic-initiate/wizard"},
	"soldier":  {[2]string{"athletics", "intimidation"}, "", "savage-attacker"},
}

// BarbarianOrigin is one proposed creation combination. Only the Human species
// is supported: Skillful gives one skill, and Versatile's origin feat may be
// Skilled, which here names three skills; its tool options are unsupported
// (PDF pp. 86-87).
type BarbarianOrigin struct {
	Species      string   `json:"species"`
	Background   string   `json:"background"`
	SpeciesSkill string   `json:"species_skill"`
	SkilledFeat  []string `json:"skilled_feat,omitempty"`
	ClassSkills  []string `json:"class_skills"`
}

// SkillProvenance is one skill proficiency and its single source. A skill
// appears once, so its Proficiency Bonus is added once.
type SkillProvenance struct {
	Skill    string `json:"skill"`
	Source   string `json:"source"`
	SourceID string `json:"source_id"`
}

// BarbarianProvenance is the previewed combination.
type BarbarianProvenance struct {
	Skills     []SkillProvenance `json:"skills"`
	Tool       string            `json:"tool,omitempty"`
	OriginFeat string            `json:"origin_feat"`
}

// PreviewBarbarianOrigin validates the combination. Every chosen skill must be
// new: the source has no rule that replaces a duplicate proficiency, so a
// duplicate choice is rejected instead of silently replaced or counted twice.
func PreviewBarbarianOrigin(o BarbarianOrigin) (*BarbarianProvenance, error) {
	bg, ok := originBackgrounds[o.Background]
	if o.Species != "human" || !ok {
		return nil, fmt.Errorf("unsupported origin: the Human species and an SRD background only")
	}
	if len(o.SkilledFeat) != 0 && len(o.SkilledFeat) != 3 {
		return nil, fmt.Errorf("the Skilled feat names exactly three skills")
	}
	if len(o.ClassSkills) != barbarianSkillChoices {
		return nil, fmt.Errorf("a Barbarian chooses exactly %d class skills", barbarianSkillChoices)
	}
	p := &BarbarianProvenance{Tool: bg.tool, OriginFeat: bg.feat}
	add := func(skill, source, sourceID string) error {
		if _, ok := skillAbilities[skill]; !ok {
			return fmt.Errorf("unknown skill %q", skill)
		}
		if slices.ContainsFunc(p.Skills, func(s SkillProvenance) bool { return s.Skill == skill }) {
			return fmt.Errorf("duplicate skill proficiency %q", skill)
		}
		p.Skills = append(p.Skills, SkillProvenance{skill, source, prefix + sourceID})
		return nil
	}
	for _, skill := range bg.skills {
		if err := add(skill, SkillFromBackground, "backgrounds/"+o.Background); err != nil {
			return nil, err
		}
	}
	if err := add(o.SpeciesSkill, SkillFromSpecies, "species/human"); err != nil {
		return nil, err
	}
	for _, skill := range o.SkilledFeat {
		if err := add(skill, SkillFromFeat, "feats/skilled"); err != nil {
			return nil, err
		}
	}
	for _, skill := range o.ClassSkills {
		if !slices.Contains(BarbarianClassSkills, skill) {
			return nil, fmt.Errorf("%q is not a Barbarian class skill", skill)
		}
		if err := add(skill, SkillFromClass, "barbarian/core-traits"); err != nil {
			return nil, err
		}
	}
	return p, nil
}
