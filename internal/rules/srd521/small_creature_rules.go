package srd521

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// The traits of the small creatures (small_creatures.go). Each is a rule
// function over a pinned record: it reads only the facts its caller states and
// grants nothing the record does not print.

func (c Creature) hasTrait(key string) bool {
	return slices.ContainsFunc(c.Record.Traits, func(t MonsterMechanic) bool { return t.Key == key })
}

// packTactics is Advantage on an attack roll when an ally that isn't
// Incapacitated is within 5 feet of the target. Without the trait or a ruled
// ally nothing is granted.
func (c Creature) packTactics(ally *PackAlly) bool {
	return c.hasTrait("trait/pack-tactics") && ally != nil && ally.DistanceFeet >= 0 && ally.DistanceFeet <= 5 && !ally.Incapacitated
}

// Damage is what the creature takes from one instance after its Resistance
// (halved, rounded down) or Immunity.
func (c Creature) Damage(damageType string, amount int) int {
	damageType = strings.ToLower(damageType)
	switch {
	case slices.Contains(c.Record.Immunities, damageType):
		return 0
	case slices.Contains(c.Record.Resistances, damageType):
		return amount / 2
	}
	return amount
}

// ConditionImmune reports a condition the creature ignores.
func (c Creature) ConditionImmune(condition string) bool {
	return slices.Contains(c.Record.ConditionImmunities, strings.ToLower(condition))
}

// SenseRange is a special sense's range in feet, or 0.
func (c Creature) SenseRange(sense string) int { return c.Record.Senses.Special[sense] }

// Perceives reports that a special sense reaches a target at distance feet:
// Blindsight 60 reaches 60 feet but not 61.
func (c Creature) Perceives(sense string, distanceFeet int) bool {
	r := c.SenseRange(sense)
	return r > 0 && distanceFeet >= 0 && distanceFeet <= r
}

// SaveAdvantageAgainstMagic is Magic Resistance: Advantage on saving throws
// against spells and other magical effects, and on no other save.
func (c Creature) SaveAdvantageAgainstMagic(magical bool) bool {
	return magical && c.hasTrait("trait/magic-resistance")
}

// CanSpeak is false for a creature whose languages are only understood: it
// can't supply a Verbal component.
func (c Creature) CanSpeak() bool {
	return !slices.ContainsFunc(c.Record.Languages, func(l string) bool { return strings.Contains(l, "can’t speak") })
}

// BreathesAir and BreathesWater: Amphibious does both; Water Breathing is
// water only; every other record breathes air.
func (c Creature) BreathesAir() bool {
	return !c.hasTrait("trait/water-breathing") || c.hasTrait("trait/amphibious")
}

func (c Creature) BreathesWater() bool {
	return c.hasTrait("trait/water-breathing") || c.hasTrait("trait/amphibious")
}

// ProvokesOpportunityAttack reports whether leaving an enemy's reach by the
// named movement ("walk", "fly", ...) provokes one. Agile ignores it for any
// movement; Flyby only when the creature flies out.
func (c Creature) ProvokesOpportunityAttack(movement string) bool {
	switch {
	case c.hasTrait("trait/agile"):
		return false
	case c.hasTrait("trait/flyby"):
		return movement != "fly"
	}
	return true
}

// NeedsClimbCheck: Spider Climb climbs difficult surfaces, ceilings included,
// without an ability check. A climber without the trait is not rated here.
func (c Creature) NeedsClimbCheck() bool { return !c.hasTrait("trait/spider-climb") }

// JumpFeet is the creature's Long and High Jump. The Frog's Standing Leap is
// 10 and 5 feet with or without a running start; a Jumper uses its Dexterity
// score for the Long Jump and 3 + its Dexterity modifier for the High Jump,
// halved without a 10-foot running start; any other creature uses Strength.
func (c Creature) JumpFeet(running bool) (long, high int) {
	if c.hasTrait("trait/standing-leap") {
		return 10, 5
	}
	ability := "str"
	if c.hasTrait("trait/jumper") {
		ability = "dex"
	}
	a := c.Record.Abilities[ability]
	long, high = a.Score, max(0, 3+a.Modifier)
	if !running {
		long, high = long/2, high/2
	}
	return long, high
}

// Illumination is the Giant Fire Beetle's light: Bright Light in a 10-foot
// radius and Dim Light for 10 feet more.
const (
	BeetleBrightFeet = 10
	BeetleDimFeet    = 10
)

// LightAt is the light the Beetle sheds at a distance: "bright", "dim" or "".
func (c Creature) LightAt(distanceFeet int) string {
	switch {
	case !c.hasTrait("trait/illumination") || distanceFeet < 0:
		return ""
	case distanceFeet <= BeetleBrightFeet:
		return "bright"
	case distanceFeet <= BeetleBrightFeet+BeetleDimFeet:
		return "dim"
	}
	return ""
}

// MimicryInsightDC is the DC of the Raven's Mimicry check.
const MimicryInsightDC = 10

// Mimic is the Raven repeating a simple sound it has heard. A sound it hasn't
// heard, or a language, isn't offered. It reports whether a hearer with this
// Wisdom (Insight) total discerns the imitation.
func (c Creature) Mimic(heard bool, insightTotal int) (discerned bool, err error) {
	switch {
	case !c.hasTrait("trait/mimicry"):
		return false, fmt.Errorf("%s has no Mimicry", c.Record.Name)
	case !heard:
		return false, fmt.Errorf("Mimicry repeats only simple sounds the creature has heard")
	}
	return insightTotal >= MimicryInsightDC, nil
}

// SqueezesThrough: Compression moves through a space as narrow as 1 inch
// without extra movement.
func (c Creature) SqueezesThrough(widthInches float64) bool {
	return c.hasTrait("trait/compression") && widthInches >= 1
}

// IgnoresWebRestrictions is Web Walker: it ignores movement restrictions caused by
// webs and knows where any creature touching the same web is.
func (c Creature) IgnoresWebRestrictions() bool { return c.hasTrait("trait/web-walker") }

// BubbleDash is the Seahorse's action: while underwater it moves up to its Swim
// Speed without provoking Opportunity Attacks. Out of water it is refused.
func (c Creature) BubbleDash(underwater bool) (feet int, provokes bool, err error) {
	if !slices.ContainsFunc(c.Record.Actions, func(a MonsterAction) bool { return a.ID == "bubble-dash" }) {
		return 0, true, fmt.Errorf("%s has no Bubble Dash", c.Record.Name)
	}
	if !underwater {
		return 0, true, fmt.Errorf("Bubble Dash works only while underwater")
	}
	return c.Record.Speeds["swim"], false, nil
}

// OctopusInkCloudRuns is false: the Octopus's Ink Cloud Reaction is retained
// data, owned by its own item (#1717).
const OctopusInkCloudRuns = false

// ImpShape is the Imp after a Shape-Shift: its true statistics with the form's
// Speed. Its Hit Points, attacks and everything but Speed stay the Imp's, and
// any equipment it wears or carries isn't transformed.
type ImpShape struct {
	Form string
	// Speeds are the form's Speeds; every other statistic is the Imp's.
	Speeds map[string]int
	// Equipment stays as it was.
	EquipmentTransformed bool
}

// ImpForms are the Speeds the Imp's forms have (PDF p. 300).
var impForms = map[string]map[string]int{
	"rat":    {"walk": 20},
	"raven":  {"walk": 20, "fly": 60},
	"spider": {"walk": 20, "climb": 20},
}

// ShapeShift returns the Imp's shape for a form, "true" for its own. The Imp
// keeps its Hit Points (the caller owns the current value) and its Sting; the
// beast's own record, HP and attacks are never used.
func (c Creature) ShapeShift(form string) (ImpShape, error) {
	if c.Slug != "imp" {
		return ImpShape{}, fmt.Errorf("%s can't Shape-Shift", c.Record.Name)
	}
	if form == "true" {
		return ImpShape{Form: form, Speeds: maps.Clone(c.Record.Speeds)}, nil
	}
	speeds, ok := impForms[form]
	if !ok {
		return ImpShape{}, fmt.Errorf("the Imp resembles a rat, a raven or a spider")
	}
	return ImpShape{Form: form, Speeds: maps.Clone(speeds)}, nil
}
