package srd521

import (
	"fmt"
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

// The Octopus's Ink Cloud (1/Day), a Reaction to a creature that ends its turn within
// InkFeet of it underwater: the ink hides what is behind it for InkRounds rounds, and
// the Octopus moves up to its Swim Speed (combat/ink.go).
const (
	InkCloud       = "ink-cloud"
	InkCloudSource = beastsPage + "octopus"
	InkFeet        = 5
	InkRounds      = 10
	// InkKey is the creature's record of when it spent the use. Its own Long Rest
	// returns it (CreatureUseSpent).
	InkKey = "srd521_ink"
)

// ReleasesInk reports the Octopus's stat block. The Giant Octopus releases its ink when
// it takes damage, which Edda doesn't play.
func (m Monster) ReleasesInk() bool {
	return m.ID == InkCloudSource && slices.ContainsFunc(m.Reactions, func(a MonsterAction) bool { return a.ID == InkCloud })
}
