package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// What a check can involve beside its ability and skill, as the storyteller
// rules it. A feature, an item or a spell can help only with one of these.
const (
	InvolvesClimbing  = "climbing"
	InvolvesSwimming  = "swimming"
	InvolvesSight     = "sight"
	InvolvesHearing   = "hearing"
	InvolvesCloseLook = "examining-within-1-foot"
	InvolvesDwarves   = "dealing-with-dwarves"
	InvolvesQuarry    = "finding-marked-quarry"

	// AgainstExtremeCold and AgainstExtremeHeat are the environment's saves, which
	// some characters make without a roll.
	AgainstExtremeCold = "extreme-cold"
	AgainstExtremeHeat = "extreme-heat"
	// WithoutAir is a place where nobody could breathe.
	WithoutAir = "without-air"

	// CircumstanceLimit is the most characters a reason for Advantage or
	// Disadvantage has.
	CircumstanceLimit = 80
)

// involvedSkills are the skills whose checks something helps for the sake of
// what they involve.
var involvedSkills = map[string][]string{
	InvolvesClimbing:  {"athletics"},
	InvolvesSwimming:  {"athletics"},
	InvolvesSight:     {"perception"},
	InvolvesCloseLook: {"investigation"},
	InvolvesDwarves:   {"persuasion"},
	InvolvesQuarry:    {"perception", "survival"},
}

// CheckInvolves lists what the storyteller can say a check involves.
func CheckInvolves() []string {
	return []string{InvolvesClimbing, InvolvesSwimming, InvolvesSight, InvolvesHearing, InvolvesCloseLook, InvolvesDwarves, InvolvesQuarry}
}

// SaveAgainst lists the conditions and the weather that some characters resist more
// easily.
func SaveAgainst() []string {
	return []string{ConditionCharmed, ConditionFrightened, ConditionPoisoned, AgainstExtremeCold, AgainstExtremeHeat}
}

// WeatherDamage is the damage type whose Resistance or Immunity makes a creature
// succeed on a save against extreme cold or heat, or "" for a condition (SRD 5.2.1
// "Environmental Effects"; adapted, see Attribution).
func WeatherDamage(against string) string {
	switch against {
	case AgainstExtremeCold:
		return "cold"
	case AgainstExtremeHeat:
		return "fire"
	}
	return ""
}

// WeatherImmunity names what makes the character succeed on a save against extreme cold
// or heat without a roll, or "".
func WeatherImmunity(sheet *CharacterSheet, stats []byte, against string, now int) string {
	damage := WeatherDamage(against)
	if damage == "" || sheet == nil {
		return ""
	}
	for _, r := range sheet.Resistances {
		if r.DamageType == damage {
			return r.Name
		}
	}
	for _, to := range []string{against, damage} {
		if name, _ := WornImmunity(stats, to, now); name != "" {
			return name
		}
	}
	return ""
}

// HotArmor names the Medium or Heavy armor the character wears, which gives its saves
// against extreme heat Disadvantage, or is "".
func HotArmor(stats []byte) string {
	worn := readWearing(stats).Armor
	if armor, ok := lookupArmor(worn); ok && armor.ArmorCategory != "light" {
		return armorNames[worn]
	}
	return ""
}

// Circumstances are what the storyteller says about a check beside what it
// tests and its DC. The player reads all of it.
type Circumstances struct {
	Involves []string `json:"involves,omitempty"`
	// Against is the condition a saving throw avoids or ends, or the extreme cold or
	// heat it is made in.
	Against string `json:"against,omitempty"`
	// Spell says that a saving throw is against a spell.
	Spell bool `json:"spell,omitempty"`
	// Deathly says that a saving throw is against a Necromancy spell or a harmful effect
	// that comes from an Undead.
	Deathly bool `json:"undead,omitempty"`
	// Gear is the name of one item the character uses for it.
	Gear string `json:"gear,omitempty"`
	// Advantage and Disadvantage say why the scene gives one.
	Advantage    string `json:"advantage,omitempty"`
	Disadvantage string `json:"disadvantage,omitempty"`
}

// Validate says what is wrong with the circumstances for a kind of check.
func (c Circumstances) Validate(kind string) error {
	for _, what := range c.Involves {
		if !slices.Contains(CheckInvolves(), what) {
			return fmt.Errorf("involves can't be %q", what)
		}
	}
	switch {
	case len(c.Involves) > 0 && kind != AbilityCheck:
		return fmt.Errorf("involves is for an ability check")
	case c.Against != "" && kind != SavingThrow:
		return fmt.Errorf("against is for a saving throw")
	case c.Against != "" && !slices.Contains(SaveAgainst(), c.Against):
		return fmt.Errorf("against can't be %q", c.Against)
	case c.Deathly && kind != SavingThrow:
		return fmt.Errorf("undead is for a saving throw")
	case c.Spell && kind != SavingThrow:
		return fmt.Errorf("spell is for a saving throw")
	}
	for _, reason := range []string{c.Advantage, c.Disadvantage} {
		if len([]rune(reason)) > CircumstanceLimit {
			return fmt.Errorf("a reason for Advantage or Disadvantage must be at most %d characters", CircumstanceLimit)
		}
	}
	return nil
}

// Any reports that the storyteller said anything.
func (c Circumstances) Any() bool { return len(c.Involves) > 0 || len(c.Lines()) > 0 }

// Lines tells the player the circumstances, one sentence each.
func (c Circumstances) Lines() []string {
	var out []string
	for _, line := range []struct{ start, what string }{{"Advantage: ", c.Advantage}, {"Disadvantage: ", c.Disadvantage}, {"You use: ", c.Gear}} {
		if line.what != "" {
			out = append(out, line.start+strings.TrimRight(line.what, "."))
		}
	}
	for _, sense := range []string{InvolvesSight, InvolvesHearing} {
		if slices.Contains(c.Involves, sense) {
			out = append(out, "It relies on "+sense)
		}
	}
	if WeatherDamage(c.Against) != "" {
		out = append(out, "It is against "+strings.ReplaceAll(c.Against, "-", " "))
	} else if c.Against != "" {
		out = append(out, "It is against the "+titleWord(c.Against)+" condition")
	}
	if c.Spell {
		out = append(out, "It is against a spell")
	}
	return out
}

// CheckRuling is what circumstances do to one character's check, once the
// server has compared them with its records.
type CheckRuling struct {
	Involves []string
	// Bonus is what gear adds, and Advantage what gives it, by name.
	Bonus, Advantage []Term
	Disadvantage     []string
	// Spell says that a saving throw is against a spell.
	Spell bool
	// Deathly says that it is against a Necromancy spell or an Undead's effect.
	Deathly bool
}

// gearRule is what one item does for a check that uses it. The storyteller says
// that the item fits the attempt: that a map shows the place, a book is about the
// topic, or a costume looks like the person.
type gearRule struct {
	kind, ability string
	skills        []string
	bonus         int
	helps         string
	// never says why no check uses it.
	never string
}

// checkGear are the items that help a check but aren't tools (SRD 5.2.1 PDF
// pp. 96-100, 192 and 242; adapted, see Attribution).
var checkGear = map[string]gearRule{
	"bedroll/variant/standard":          {never: "in its Bedroll the character succeeds automatically on saving throws against extreme cold, so there is nothing to roll"},
	"blanket/variant/standard":          {kind: SavingThrow, ability: "constitution", helps: "Constitution saving throws against extreme cold"},
	"book/variant/standard":             {ability: "intelligence", skills: []string{"arcana", "history", "nature", "religion"}, bonus: 5, helps: "Intelligence (Arcana, History, Nature or Religion) checks about its topic"},
	"costume/variant/standard":          {helps: "ability checks to impersonate someone"},
	"crowbar/variant/standard":          {ability: "strength", helps: "Strength checks where its leverage works"},
	"magnifying-glass/variant/standard": {helps: "ability checks to appraise or inspect a detailed item"},
	"map/variant/standard":              {ability: "wisdom", skills: []string{"survival"}, bonus: 5, helps: "Wisdom (Survival) checks to find the way in the place it shows"},
	"perfume/variant/standard":          {ability: "charisma", skills: []string{"persuasion"}, helps: "Charisma (Persuasion) checks to influence an Indifferent Humanoid within 5 feet"},
	"pole/variant/standard":             {ability: "strength", skills: []string{"athletics"}, helps: "Strength (Athletics) checks to vault in a jump"},
	"ram-portable/variant/standard":     {ability: "strength", bonus: 4, helps: "Strength checks to break down a door"},
	"rope-of-climbing/variant/standard": {helps: "ability checks to climb it while it is knotted"},
}

// CheckGear is an item a character uses for a check.
type CheckGear struct {
	// Identity is its catalogue ID, and Name what the character calls it.
	Identity, Name string
	// Proficient says the character is proficient with it, if it is a tool.
	Proficient bool
	// Applied says that the character wears the Perfume now.
	Applied bool
}

// CheckGearFor reads an item a character uses for a check. ok is false for one
// that helps no check.
func CheckGearFor(identity, name string, stats []byte) (gear CheckGear, ok bool) {
	gear = CheckGear{Identity: identity, Name: name}
	if l := toolListing(identity); l.tool != nil {
		gear.Identity, gear.Proficient = l.Identity, toolProficient(l, stats)
		return gear, true
	}
	_, ok = checkGear[strings.TrimPrefix(identity, toolPrefix)]
	return gear, ok
}

// IsPerfume reports Perfume, which helps for an hour after the character put it on.
func (g CheckGear) IsPerfume() bool { return g.Identity == EquipmentIdentityForSlug(PerfumeID) }

// Refusal says why gear doesn't help with this check, or "".
func (g CheckGear) Refusal(check Check) string {
	if l := toolListing(g.Identity); l.tool != nil {
		if check.Kind != AbilityCheck {
			return g.Name + " helps with ability checks only"
		}
		if check.Ability != l.tool.Ability {
			return fmt.Sprintf("a check with %s uses %s", g.Name, titleWord(l.tool.Ability))
		}
		return ""
	}
	r, ok := checkGear[strings.TrimPrefix(g.Identity, toolPrefix)]
	if !ok {
		return g.Name + " helps with no check"
	}
	if r.never != "" {
		return r.never
	}
	kind := r.kind
	if kind == "" {
		kind = AbilityCheck
	}
	if check.Kind != kind || r.ability != "" && check.Ability != r.ability || len(r.skills) > 0 && !slices.Contains(r.skills, check.Skill) {
		return g.Name + " helps with " + r.helps
	}
	return ""
}

// Rule returns check with what the storyteller said about it. gear is the item
// it names, or nil, and helps are the live effects that give it Advantage.
func (c Circumstances) Rule(check Check, gear *CheckGear, helps []Term) Check {
	ruling := CheckRuling{Involves: c.Involves, Advantage: slices.Clone(helps), Spell: c.Spell, Deathly: c.Deathly}
	if c.Advantage != "" {
		ruling.Advantage = append(ruling.Advantage, Term{Label: strings.TrimRight(c.Advantage, ".")})
	}
	if c.Disadvantage != "" {
		ruling.Disadvantage = append(ruling.Disadvantage, strings.TrimRight(c.Disadvantage, "."))
	}
	check.Against = c.Against
	check.Senses.Sight = check.Senses.Sight || slices.Contains(c.Involves, InvolvesSight)
	check.Senses.Hearing = check.Senses.Hearing || slices.Contains(c.Involves, InvolvesHearing)
	if gear != nil && gear.Refusal(check) == "" {
		if l := toolListing(gear.Identity); l.tool != nil {
			check.Tool, check.trainedTool = strings.TrimSuffix(strings.TrimPrefix(l.Identity, toolPrefix), "/variant/standard"), gear.Proficient
		} else if r := checkGear[strings.TrimPrefix(gear.Identity, toolPrefix)]; r.bonus > 0 {
			ruling.Bonus = append(ruling.Bonus, Term{Label: gear.Name, Value: r.bonus, SourceID: gear.Identity})
		} else {
			ruling.Advantage = append(ruling.Advantage, Term{Label: gear.Name, SourceID: gear.Identity})
		}
	}
	check.Ruling = ruling
	return check
}

// involvedRolls are the rolls beside the check's skill that a worn item can help
// with.
func (check Check) involvedRolls() []string {
	if check.Kind != AbilityCheck {
		return nil
	}
	rolls := slices.Clone(check.Ruling.Involves)
	if check.Senses.Sight && !slices.Contains(rolls, InvolvesSight) {
		rolls = append(rolls, InvolvesSight)
	}
	return slices.DeleteFunc(rolls, func(roll string) bool { return !slices.Contains(involvedSkills[roll], check.Skill) })
}

// rulingAdvantage names what gives a check Advantage because of its
// circumstances: a worn item, the storyteller's reason, gear, a live effect, or
// proficiency with both the tool and the skill it uses.
func rulingAdvantage(sheet *CharacterSheet, check Check) []Term {
	var out []Term
	for _, roll := range check.involvedRolls() {
		if item, has := sheet.itemAdvantage[roll]; has && !slices.Contains(out, item) {
			out = append(out, item)
		}
	}
	if check.Ruling.Spell && check.Kind == SavingThrow && sheet.spellSave.Label != "" {
		out = append(out, sheet.spellSave)
	}
	out = append(out, check.Ruling.Advantage...)
	if check.Kind == AbilityCheck && check.trainedTool && skillProficient(sheet, check.Skill) {
		out = append(out, Term{Label: "proficiency with both the tool and the skill", SourceID: prefix + "character/tool-proficiency"})
	}
	return out
}

func skillProficient(sheet *CharacterSheet, skill string) bool {
	value := sheet.Skills[skill]
	return hasTerm(value, prefix+"character/skill-proficiencies") || hasTerm(value, prefix+"character/expertise")
}

// rulingModifier adds what the circumstances add to an ability check: gear, worn
// items and proficiency with a tool whose skill the character isn't proficient
// in. The Proficiency Bonus counts once.
func rulingModifier(sheet *CharacterSheet, check Check, modifier Value) Value {
	if check.Kind != AbilityCheck {
		return modifier
	}
	terms := slices.Clone(modifier.Derivation)
	if check.trainedTool && check.Skill != "" && !skillProficient(sheet, check.Skill) {
		jack := hasTerm(Value{Derivation: terms}, jackOfAllTradesSource)
		terms = slices.DeleteFunc(terms, func(t Term) bool {
			return t.SourceID == jackOfAllTradesSource || jack && strings.HasSuffix(t.Label, raisedProficiency)
		})
		terms = append(terms, Term{Label: "Tool proficiency", Value: sheet.Proficiency.Value, SourceID: prefix + "character/tool-proficiency"})
	}
	for _, roll := range check.involvedRolls() {
		if item, has := sheet.itemBonus[roll]; has && !slices.Contains(terms, item) {
			terms = append(terms, item)
		}
	}
	terms = append(terms, check.Ruling.Bonus...)
	if len(terms) == len(modifier.Derivation) && !check.trainedTool {
		return modifier
	}
	return derived(terms...)
}

// RulingNotes tells the player before the roll what the circumstances of a check
// do to its dice. What they add is in the modifier.
func RulingNotes(sheet *CharacterSheet, check Check) (notes, sources []string) {
	for _, by := range rulingAdvantage(sheet, check) {
		notes = append(notes, "Advantage on this roll ("+by.Label+"): roll two d20s and keep the higher.")
		if by.SourceID != "" {
			sources = append(sources, by.SourceID)
		}
	}
	if check.Kind == SavingThrow && check.Against != "" {
		if name, source := SpeciesSaveAdvantage(sheet, check.Ability, check.Against); name != "" {
			notes = append(notes, "Advantage on this roll ("+name+"): roll two d20s and keep the higher.")
			sources = append(sources, source)
		}
	}
	for _, reason := range check.Ruling.Disadvantage {
		notes = append(notes, "Disadvantage on this roll ("+reason+"): roll two d20s and keep the lower.")
	}
	return notes, sources
}
