package srd521

import (
	"fmt"
	"slices"
)

// First-class traits and creation proficiency provenance (SRD 5.2.1 PDF pp.
// 19-23, 28, 31, 36-37, 41-42, 47, 49 and 83-87; adapted, see Attribution). It
// validates one complete first-class combination and records where each
// proficiency comes from. It previews only: nothing stores a character,
// grants class eligibility, applies a species, feat, cantrip or check effect,
// or covers the narrower multiclass grants.

// Provenance sources of a proficiency.
const (
	SkillFromBackground = "background"
	SkillFromSpecies    = "species"
	SkillFromFeat       = "feat"
	SkillFromClass      = "class"
	// FromOrder is the Cleric's Divine Order or the Druid's Primal Order.
	FromOrder = "order"
)

// BarbarianClassSkills are the class's skill options; a Barbarian chooses 2
// (PDF p. 28).
var BarbarianClassSkills = classTraitTable["barbarian"].skills

// classSkillChoices is the number of class skills most classes here choose; the
// Bard and Ranger choose three (PDF p. 57).
const classSkillChoices = 2

// classSkillCount is how many class skills a first-class character of the class
// chooses.
func (t classTraits) classSkillCount() int {
	if t.skillChoices > 0 {
		return t.skillChoices
	}
	return classSkillChoices
}

// classTraits are a class's first-class traits.
type classTraits struct {
	hitDie                       int
	saves, weapons, armor, tools []string
	skills                       []string
	toolChoice                   bool
	// skillChoices is how many class skills the class chooses; 0 means 2.
	skillChoices int
	order        string
	orders       map[string]classOrder
}

// classOrder is one Divine or Primal Order option: its proficiencies, or its
// extra cantrip and the skills whose Intelligence checks add the Wisdom
// modifier (minimum +1). Edda records the latter and applies neither yet.
type classOrder struct {
	weapons, armor []string
	extraCantrips  int
	wisdomOnSkills []string
}

var classTraitTable = map[string]classTraits{
	"bard": {hitDie: 8, saves: []string{"dexterity", "charisma"}, weapons: []string{"simple"}, armor: []string{"light"},
		skills: []string{"acrobatics", "animal-handling", "arcana", "athletics", "deception", "history", "insight", "intimidation", "investigation", "medicine", "nature", "perception", "performance", "persuasion", "religion", "sleight-of-hand", "stealth", "survival"}, skillChoices: 3},
	"barbarian": {hitDie: 12, saves: []string{"strength", "constitution"}, weapons: []string{"simple", "martial"}, armor: []string{"light", "medium", "shields"},
		skills: []string{"animal-handling", "athletics", "intimidation", "nature", "perception", "survival"}},
	"fighter": {hitDie: 10, saves: []string{"strength", "constitution"}, weapons: []string{"simple", "martial"}, armor: []string{"light", "medium", "heavy", "shields"},
		skills: []string{"acrobatics", "animal-handling", "athletics", "history", "insight", "intimidation", "persuasion", "perception", "survival"}},
	"cleric": {hitDie: 8, saves: []string{"wisdom", "charisma"}, weapons: []string{"simple"}, armor: []string{"light", "medium", "shields"},
		skills: []string{"history", "insight", "medicine", "persuasion", "religion"}, order: "cleric/divine-order",
		orders: map[string]classOrder{"protector": {weapons: []string{"martial"}, armor: []string{"heavy"}}, "thaumaturge": {extraCantrips: 1, wisdomOnSkills: []string{"arcana", "religion"}}}},
	"druid": {hitDie: 8, saves: []string{"intelligence", "wisdom"}, weapons: []string{"simple"}, armor: []string{"light", "shields"}, tools: []string{"herbalism-kit"},
		skills: []string{"animal-handling", "arcana", "insight", "medicine", "nature", "perception", "religion", "survival"}, order: "druid/primal-order",
		orders: map[string]classOrder{"warden": {weapons: []string{"martial"}, armor: []string{"medium"}}, "magician": {extraCantrips: 1, wisdomOnSkills: []string{"arcana", "nature"}}}},
	"ranger": {hitDie: 10, saves: []string{"strength", "dexterity"}, weapons: []string{"simple", "martial"}, armor: []string{"light", "medium", "shields"},
		skills: []string{"animal-handling", "athletics", "insight", "investigation", "nature", "perception", "stealth", "survival"}, skillChoices: 3},
	"paladin": {hitDie: 10, saves: []string{"wisdom", "charisma"}, weapons: []string{"simple", "martial"}, armor: []string{"light", "medium", "heavy", "shields"},
		skills: []string{"athletics", "insight", "intimidation", "medicine", "persuasion", "religion"}},
	"monk": {hitDie: 8, saves: []string{"strength", "dexterity"}, weapons: []string{"simple", "martial-light"}, armor: []string{},
		skills: []string{"acrobatics", "athletics", "history", "insight", "religion", "stealth"}, toolChoice: true},
	"warlock": {hitDie: 8, saves: []string{"wisdom", "charisma"}, weapons: []string{"simple"}, armor: []string{"light"},
		skills: []string{"arcana", "deception", "history", "intimidation", "investigation", "nature", "religion"}},
	// The Rogue's martial training covers only weapons with Finesse or Light
	// (RogueWeaponProficient).
	"rogue": {hitDie: 8, saves: []string{"dexterity", "intelligence"}, weapons: []string{"simple", "martial-finesse-or-light"}, armor: []string{"light"}, tools: []string{"thieves-tools"},
		skills: []string{"acrobatics", "athletics", "deception", "insight", "intimidation", "investigation", "perception", "persuasion", "sleight-of-hand", "stealth"}, skillChoices: 4},
	"sorcerer": {hitDie: 6, saves: []string{"constitution", "charisma"}, weapons: []string{"simple"}, armor: []string{},
		skills: []string{"arcana", "deception", "insight", "intimidation", "persuasion", "religion"}},
	"wizard": {hitDie: 6, saves: []string{"intelligence", "wisdom"}, weapons: []string{"simple"}, armor: []string{},
		skills: []string{"arcana", "history", "insight", "investigation", "medicine", "nature", "religion"}},
}

// monkTools are the Monk's tool options: one type of Artisan's Tools or one
// Musical Instrument (PDF pp. 49 and 93-94).
var monkTools = []string{
	"alchemists-supplies", "brewers-supplies", "calligraphers-supplies", "carpenters-tools", "cartographers-tools", "cobblers-tools", "cooks-utensils", "glassblowers-tools", "jewelers-tools", "leatherworkers-tools", "masons-tools", "painters-supplies", "potters-tools", "smiths-tools", "tinkers-tools", "weavers-tools", "woodcarvers-tools",
	"bagpipes", "drum", "dulcimer", "flute", "horn", "lute", "lyre", "pan-flute", "shawm", "viol",
}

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

// ClassOrigin is one proposed first-class creation combination. A Human's
// Skillful gives one skill, and Versatile's origin feat may be Skilled, which
// here names three skills; its tool options are unsupported (PDF pp. 86-87). An
// Elf's Keen Senses gives one of three skills, and other species give none. Tool is the Monk's chosen tool and Order the
// Cleric's or Druid's chosen order; other classes leave them empty.
type ClassOrigin struct {
	Class        string   `json:"class"`
	Species      string   `json:"species"`
	Background   string   `json:"background"`
	SpeciesSkill string   `json:"species_skill"`
	SkilledFeat  []string `json:"skilled_feat,omitempty"`
	ClassSkills  []string `json:"class_skills"`
	Tool         string   `json:"tool,omitempty"`
	Order        string   `json:"order,omitempty"`
}

// BarbarianOrigin is a ClassOrigin whose class is the Barbarian.
type BarbarianOrigin = ClassOrigin

// SkillProvenance is one skill proficiency and its single source. A skill
// appears once, so its Proficiency Bonus is added once.
type SkillProvenance struct {
	Skill    string `json:"skill"`
	Source   string `json:"source"`
	SourceID string `json:"source_id"`
}

// Proficiency is one saving throw, weapon, armor or tool proficiency and its
// single source.
type Proficiency struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Source   string `json:"source"`
	SourceID string `json:"source_id"`
}

// OrderEffect is a chosen order's recorded, not yet applied, effect: extra
// cantrips, and the skills whose Intelligence checks add the Wisdom modifier
// (minimum +1).
type OrderEffect struct {
	ExtraCantrips  int      `json:"extra_cantrips"`
	WisdomOnSkills []string `json:"wisdom_on_skills"`
	SourceID       string   `json:"source_id"`
}

// ClassProvenance is the previewed combination. Tool is the background's tool.
type ClassProvenance struct {
	Class         string            `json:"class"`
	HitDie        int               `json:"hit_die"`
	Skills        []SkillProvenance `json:"skills"`
	Proficiencies []Proficiency     `json:"proficiencies"`
	Tool          string            `json:"tool,omitempty"`
	OriginFeat    string            `json:"origin_feat"`
	Order         string            `json:"order,omitempty"`
	OrderEffect   *OrderEffect      `json:"order_effect,omitempty"`
}

// BarbarianProvenance is the previewed Barbarian combination.
type BarbarianProvenance = ClassProvenance

// PreviewBarbarianOrigin validates a Barbarian combination.
func PreviewBarbarianOrigin(o BarbarianOrigin) (*BarbarianProvenance, error) {
	o.Class = "barbarian"
	return PreviewClassOrigin(o)
}

// PreviewClassOrigin validates the combination. Every chosen skill and tool
// must be new: the source has no rule that replaces a duplicate proficiency,
// so a duplicate choice is rejected instead of silently replaced or counted
// twice.
func PreviewClassOrigin(o ClassOrigin) (*ClassProvenance, error) {
	traits, ok := classTraitTable[o.Class]
	if !ok {
		return nil, fmt.Errorf("unsupported class: Barbarian, Bard, Cleric, Druid, Fighter, Monk, Paladin, Ranger, Rogue, Sorcerer or Warlock only")
	}
	bg, ok := originBackgrounds[o.Background]
	species, known := speciesTable[o.Species]
	if !known || !ok {
		return nil, fmt.Errorf("unsupported origin: an SRD species and background only")
	}
	if human := o.Species == speciesHuman; !human && (len(o.SkilledFeat) != 0 || (len(species.skills) > 0) != slices.Contains(species.skills, o.SpeciesSkill) || len(species.skills) == 0 && o.SpeciesSkill != "") {
		return nil, fmt.Errorf("a %s has no such skill", species.name)
	}
	if len(o.SkilledFeat) != 0 && len(o.SkilledFeat) != 3 {
		return nil, fmt.Errorf("the Skilled feat names exactly three skills")
	}
	if len(o.ClassSkills) != traits.classSkillCount() {
		return nil, fmt.Errorf("a %s chooses exactly %d class skills", featureClassLabels[o.Class], traits.classSkillCount())
	}
	order, hasOrder := traits.orders[o.Order]
	if (traits.order == "") != (o.Order == "") || (o.Order != "" && !hasOrder) {
		return nil, fmt.Errorf("a Cleric or Druid chooses exactly one of its orders; other classes choose none")
	}
	if traits.toolChoice != (o.Tool != "") || (o.Tool != "" && !slices.Contains(monkTools, o.Tool)) {
		return nil, fmt.Errorf("a Monk chooses one Artisan's Tools type or Musical Instrument; other classes choose none")
	}
	core := prefix + o.Class + "/core-traits"
	p := &ClassProvenance{Class: o.Class, HitDie: traits.hitDie, Tool: bg.tool, OriginFeat: bg.feat, Order: o.Order}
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
	if o.SpeciesSkill != "" || o.Species == speciesHuman {
		if err := add(o.SpeciesSkill, SkillFromSpecies, "species/"+o.Species); err != nil {
			return nil, err
		}
	}
	for _, skill := range o.SkilledFeat {
		if err := add(skill, SkillFromFeat, "feats/skilled"); err != nil {
			return nil, err
		}
	}
	for _, skill := range o.ClassSkills {
		if !slices.Contains(traits.skills, skill) {
			return nil, fmt.Errorf("%q is not a %s class skill", skill, featureClassLabels[o.Class])
		}
		if err := add(skill, SkillFromClass, o.Class+"/core-traits"); err != nil {
			return nil, err
		}
	}
	grant := func(kind string, ids []string, source, sourceID string) {
		for _, id := range ids {
			p.Proficiencies = append(p.Proficiencies, Proficiency{kind, id, source, sourceID})
		}
	}
	grant("save", traits.saves, SkillFromClass, core)
	grant("weapon", traits.weapons, SkillFromClass, core)
	grant("armor", traits.armor, SkillFromClass, core)
	grant("tool", traits.tools, SkillFromClass, core)
	if o.Tool != "" {
		if o.Tool == bg.tool {
			return nil, fmt.Errorf("duplicate tool proficiency %q", o.Tool)
		}
		grant("tool", []string{o.Tool}, SkillFromClass, core)
	}
	if o.Order != "" {
		source := prefix + traits.order
		grant("weapon", order.weapons, FromOrder, source)
		grant("armor", order.armor, FromOrder, source)
		if order.extraCantrips > 0 {
			p.OrderEffect = &OrderEffect{order.extraCantrips, order.wisdomOnSkills, source}
		}
	}
	return p, nil
}

// PrimalKnowledgeLevel is the Barbarian level of Primal Knowledge.
const PrimalKnowledgeLevel = 3

// PreviewPrimalKnowledgeSkill adds the one additional skill Primal Knowledge
// gives a Barbarian of level 3 or more (PDF p. 29) to a previewed Barbarian
// combination. It must be one of the six Barbarian class skills the character
// does not already have: the source has no replacement for a duplicate, so an
// owned skill is refused. The skill's source is recorded as Primal Knowledge,
// and the combination can take it once. It returns a new combination and
// changes nothing; the Strength substitution is a separate rule.
func PreviewPrimalKnowledgeSkill(p *ClassProvenance, level int, chosen string) (*ClassProvenance, error) {
	if p == nil || p.Class != "barbarian" || level < PrimalKnowledgeLevel || level > 20 {
		return nil, fmt.Errorf("Primal Knowledge needs a Barbarian of level %d or more", PrimalKnowledgeLevel)
	}
	source := prefix + "barbarian/primal-knowledge"
	switch {
	case slices.ContainsFunc(p.Skills, func(s SkillProvenance) bool { return s.SourceID == source }):
		return nil, fmt.Errorf("Primal Knowledge already gave a skill")
	case !slices.Contains(BarbarianClassSkills, chosen):
		return nil, fmt.Errorf("%q is not one of the Barbarian's class skills", chosen)
	case slices.ContainsFunc(p.Skills, func(s SkillProvenance) bool { return s.Skill == chosen }):
		return nil, fmt.Errorf("you already have a proficiency in %q", chosen)
	}
	next := *p
	next.Skills = append(slices.Clone(p.Skills), SkillProvenance{chosen, SkillFromClass, source})
	next.Proficiencies = slices.Clone(p.Proficiencies)
	return &next, nil
}
