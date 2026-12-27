package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Metamagic on a cast (SRD 5.2.1 PDF pp. 66-67; adapted, see Attribution).
// The isolated Sorcerer names its options after the cohort entry, each behind
// a "+":
//
//	<spell>[:<choice>]+<option>[+<option>…]
//	careful-spell=<creature id>[,<creature id>…]   the creatures it protects
//	heightened-spell=<creature id>                  the creature with Disadvantage
//
// The preview prices the options with PlanMetamagic and writes nothing; the
// confirmation spends the points with the cast. Each option changes the cast
// as printed:
//
//   - Careful Spell: up to the Charisma modifier (at least 1) of the creatures
//     in the area succeed on their save and take no damage on a success.
//   - Distant Spell: a range of 5 feet or more doubles; a Touch spell (5 feet
//     here) reaches 30 feet.
//   - Empowered Spell: up to the Charisma modifier (at least 1) of the damage
//     dice are rolled again, the lowest first and only dice below the die's
//     average; the new rolls are kept.
//   - Extended Spell: the concentration lasts twice as long (24 hours at
//     most), with Advantage on the saves that keep it.
//   - Heightened Spell: the named creature has Disadvantage on its save.
//   - Quickened Spell: the casting time becomes a Bonus Action, in an
//     encounter, where turns are tracked; no level 1 or higher spell follows
//     on that turn.
//   - Seeking Spell: a missed attack roll is rolled again and the new roll is
//     used. Its point is spent only when it rerolls.
//   - Subtle Spell: no Verbal, Somatic or Material component, except a costly
//     Material component.
//
// Careful, Heightened and Empowered Spell are played on the area spells the
// shared area resolver rolls (metamagicAreaSpells), Seeking and Empowered
// Spell on the spell attacks the shared attack resolver rolls
// (metamagicAttackSpells). Transmuted Spell uses an explicit from>to damage choice on qualified damage owners; Twinned Spell stays unplayed.

// MetamagicPick is one option named on a cast, with the creatures it names.
type MetamagicPick struct {
	Waive         bool                 `json:"waive,omitempty"`
	Option        string               `json:"option"`
	Targets       []string             `json:"targets,omitempty"`
	Transmutation *DamageTransmutation `json:"transmutation,omitempty"`
}

// SplitMetamagicEntry splits the Metamagic options off a cast entry. An entry
// without "+" has none. A misspelled, unknown or repeated option, or creatures
// named for an option that names none, makes the entry invalid.
func SplitMetamagicEntry(entry string) (string, []MetamagicPick, bool) {
	parts := strings.Split(entry, "+")
	picks := []MetamagicPick{}
	hurled, spared := false, false
	var evoker EvokerPick
	for _, part := range parts[1:] {
		// Hurl Through Hell is not Metamagic; HurlEntry reads it.
		if part == HurlOption || part == HurlSlotOption {
			if hurled {
				return "", nil, false
			}
			hurled = true
			continue
		}
		// Nor is Knocking Out a Creature; KnockOutEntry reads it.
		if part == KnockOutOption {
			if spared {
				return "", nil, false
			}
			spared = true
			continue
		}
		// Nor are the Evoker's features; EvokerEntry reads them.
		if mine, valid := evoker.evokerPart(part); mine {
			if !valid {
				return "", nil, false
			}
			continue
		}
		option, ids, named := strings.Cut(part, "=")
		option, waive := strings.CutPrefix(option, "free-")
		if waive && slices.ContainsFunc(picks, func(p MetamagicPick) bool { return p.Waive }) {
			return "", nil, false
		}
		if _, printed := MetamagicCosts[option]; !printed || slices.ContainsFunc(picks, func(p MetamagicPick) bool { return p.Option == option }) {
			return "", nil, false
		}
		pick := MetamagicPick{Option: option, Waive: waive}
		if option == "transmuted-spell" {
			var valid bool
			if pick.Transmutation, valid = parseTransmutation(ids); !named || !valid {
				return "", nil, false
			}
		} else if named {
			if option != "careful-spell" && option != "heightened-spell" {
				return "", nil, false
			}
			pick.Targets = strings.Split(ids, ",")
			if slices.Contains(pick.Targets, "") {
				return "", nil, false
			}
		}
		picks = append(picks, pick)
	}
	return parts[0], picks, true
}

// MetamagicPicks are the options a cast entry names, or none.
func MetamagicPicks(entry string) []MetamagicPick {
	_, picks, _ := SplitMetamagicEntry(entry)
	return picks
}

// MetamagicOptionNames lists the picks' options in order.
func MetamagicOptionNames(picks []MetamagicPick) []string {
	out := make([]string, 0, len(picks))
	for _, p := range picks {
		out = append(out, p.Option)
	}
	return out
}

// HasMetamagic reports a pick of option.
func HasMetamagic(picks []MetamagicPick, option string) bool {
	return slices.ContainsFunc(picks, func(p MetamagicPick) bool { return p.Option == option })
}

// metamagicAreaSpells are the area spells whose saves and damage the shared
// area resolver rolls, where Careful, Heightened and Empowered Spell apply.
var metamagicAreaSpells = []string{"acid-splash", BurningHandsSpell, "circle-of-death", ConeOfColdSpell, DelayedBlastSpell, FireballSpell, "fire-storm", FreezingSphereSpell, "ice-storm", "insect-plague", "lightning-bolt", "meteor-swarm", ShatterSpell, "sunbeam", SunburstSpell, ThunderwaveSpell, VitriolicSphereSpell}

// metamagicAttackSpells are the spell attacks the shared attack resolver
// rolls, where Seeking and Empowered Spell apply.
var metamagicAttackSpells = []string{"chill-touch", ChromaticOrbSpell, FireBoltSpell, "poison-spray", "ray-of-frost", "ray-of-sickness", ScorchingRaySpell, "shocking-grasp", SorcerousBurstSpell, "vampiric-touch"}

// HeightenedAreaSpell lists immediate effects with no later saves against the
// same cast. Repeat-save spells need a separate source-owned implementation.
func HeightenedAreaSpell(id string) bool {
	switch id {
	case "acid-splash", BurningHandsSpell, "circle-of-death", ConeOfColdSpell, FireballSpell,
		"fire-storm", "ice-storm", "lightning-bolt", "meteor-swarm", ShatterSpell, ThunderwaveSpell, VitriolicSphereSpell:
		return true
	}
	return false
}

const HeightenedSpellSource = prefix + "sorcerer/metamagic/heightened-spell"

// metamagicPlayedOn names why the cast path does not play option on the
// spell, or "".
func metamagicPlayedOn(option, id string) string {
	area, attack := slices.Contains(metamagicAreaSpells, id), slices.Contains(metamagicAttackSpells, id)
	switch {
	case option == "careful-spell" && !area,
		option == "empowered-spell" && !area && !attack,
		option == "seeking-spell" && !attack:
		return option + " is not played on this spell's cast yet."
	}
	return ""
}

// MetamagicComponentsFor is the component check of a cast with these picks:
// Subtle Spell drops the Verbal and Somatic components and a Material one
// that costs nothing.
func MetamagicComponentsFor(b *Build, spell CohortSpell, choice string, picks []MetamagicPick) string {
	if HasMetamagic(picks, "subtle-spell") {
		spell.NoVerbal, spell.Somatic = true, false
		if need := spell.ComponentNeed(); !need.Costly && !need.Consumed {
			spell.MaterialText = ""
		}
	}
	return CohortBuildComponentsFor(b, spell, choice)
}

// metamagicDayCap is Extended Spell's longest duration: 24 hours.
const metamagicDayCap = 24 * 60 * 60

// ExtendedOwnedSpellDuration returns the exact duration for the distinct
// timed item and reaction writers. It never guesses from the spell list.
func ExtendedOwnedSpellDuration(spell string) int {
	switch spell {
	case MagicWeaponSpell:
		return min(metamagicDayCap, 2*MagicWeaponDurationSeconds)
	case FeatherFallSpell:
		return min(metamagicDayCap, 2*FeatherFallSeconds)
	case GreaseSpell:
		return min(metamagicDayCap, 2*GreaseSeconds)
	}
	if s, ok := StorySpellByID(spell); ok && s.Concentration == 0 {
		return s.Span("vegetable", s.Level, true)
	}
	return 0
}

// ExtendsSpell is true even when Arcane Apotheosis waived the point cost.
func (p *MetamagicPlan) ExtendsSpell(spell string) bool {
	return p != nil && p.Spell == spell && slices.ContainsFunc(p.Charges, func(c MetamagicCharge) bool { return c.Option == "extended-spell" })
}

// MetamagicCharismaLimit is how many creatures Careful Spell protects and how
// many dice Empowered Spell rolls again: the Charisma modifier, at least 1.
func MetamagicCharismaLimit(sheet *CharacterSheet) int {
	return max(1, sheet.Abilities["charisma"].Modifier.Value)
}

// SpendMetamagicCast spends the points of every option but Seeking Spell,
// whose point is spent only when it rerolls (SpendSeeking). It checks the
// whole plan, Seeking's point included, against the current points.
func SpendMetamagicCast(b *Build, sheet *CharacterSheet, options []string, cast MetamagicCast) (*MetamagicPlan, error) {
	plan, err := PlanMetamagic(b, sheet, options, cast)
	if err != nil {
		return nil, err
	}
	upfront := plan.Total
	if slices.Contains(options, "seeking-spell") {
		upfront -= plan.Cost("seeking-spell")
	}
	b.sorcererRecord().Features.SorceryPointsSpent += upfront
	plan.PointsAfter = plan.PointsBefore - upfront
	return plan, nil
}

// EmpowerIndices picks the damage dice Empowered Spell rolls again: the
// lowest, up to the Charisma modifier (at least 1), and only dice showing less
// than the die's average.
func EmpowerIndices(sheet *CharacterSheet, rolls []int, sides int) []int {
	order := make([]int, len(rolls))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return rolls[a] - rolls[b] })
	limit := MetamagicCharismaLimit(sheet)
	out := []int{}
	for _, i := range order {
		if len(out) == limit || 2*rolls[i] >= sides+1 {
			break
		}
		out = append(out, i)
	}
	return out
}

// EmpowerNote words an Empowered Spell reroll for a receipt.
func EmpowerNote(e *EmpoweredRoll) string {
	if e == nil || len(e.Rerolled) == 0 {
		return ""
	}
	before, after := []string{}, []string{}
	for _, i := range e.Rerolled {
		before, after = append(before, fmt.Sprint(e.Before[i])), append(after, fmt.Sprint(e.After[i]))
	}
	return fmt.Sprintf(" (Empowered Spell rolls %s again: %s)", strings.Join(before, ", "), strings.Join(after, ", "))
}

func MetamagicWaiver(picks []MetamagicPick) string {
	for _, p := range picks {
		if p.Waive {
			return p.Option
		}
	}
	return ""
}

func MetamagicTransmutation(picks []MetamagicPick) *DamageTransmutation {
	for _, p := range picks {
		if p.Option == "transmuted-spell" {
			return p.Transmutation
		}
	}
	return nil
}
