package srd521

import (
	"fmt"
	"slices"
)

// The Metamagic combination protocol (SRD 5.2.1 PDF pp. 66-67; adapted, see
// Attribution). A Sorcerer applies the options it knows to a spell it casts and
// pays each option's printed cost from the one Sorcery Points pool. Normally a
// casting takes one option; Empowered Spell and Seeking Spell may be added to a
// different one. While Innate Sorcery is active, a Sorcerer with Sorcery
// Incarnate may use two options (each paid in full), still adding Empowered or
// Seeking Spell beside them. PlanMetamagic prices and checks a combination
// without changing anything; SpendMetamagicPlan pays it again against the
// current points. The isolated Sorcerer reaches them through a cast entry's
// Metamagic suffix (metamagic_cast.go).
//
// Fail closed: Transmuted Spell needs an owned damage type, and Distant, Extended and Quickened Spell
// need the spell's range, duration and casting time to match; any other
// option is checked against the cohort spell's own record and the cast paths
// that play it (metamagicPlayedOn).

// MetamagicCast is the casting a plan modifies.
const FeatureArcaneApotheosis = "arcane-apotheosis"
const apotheosisSource = prefix + "sorcerer/arcane-apotheosis"

type MetamagicCast struct {
	Waive          string
	OwnUnspentTurn bool
	Spell          CohortSpell
	PaidSlot       int
	Transmutation  *DamageTransmutation
	Choice         string
	// LeveledSpellThisTurn is true once the caster cast a level 1 or higher
	// spell on this turn; QuickenedThisTurn is true once it used Quickened Spell
	// on this turn.
	LeveledSpellThisTurn bool
	QuickenedThisTurn    bool
}

// MetamagicCharge is one option and what it costs.
type MetamagicCharge struct {
	Option string `json:"option"`
	Points int    `json:"points"`
}

// MetamagicPlan is the public account of a priced combination.
type MetamagicPlan struct {
	Waived       string            `json:"waived,omitempty"`
	RulesVersion string            `json:"rules_version"`
	Spell        string            `json:"spell"`
	Charges      []MetamagicCharge `json:"charges"`
	Total        int               `json:"total"`
	PointsBefore int               `json:"points_before"`
	PointsAfter  int               `json:"points_after"`
	// Incarnate is true when the plan holds two ordinary options.
	Incarnate bool `json:"incarnate,omitempty"`
	// QuickenedLock is true when the plan holds Quickened Spell: the caster
	// casts no other level 1 or higher spell this turn.
	QuickenedLock  bool                 `json:"quickened_lock,omitempty"`
	EffectiveLevel int                  `json:"effective_level,omitempty"`
	SourceIDs      []string             `json:"source_ids"`
	Transmutation  *DamageTransmutation `json:"transmutation,omitempty"`
	SeekingRoll    *SeekingReroll       `json:"seeking_roll,omitempty"`
}

// hasMetamagic reports a Sorcerer sheet that lists Metamagic. The row is
// capacity-only (not Playable), so HasFeature does not see it.
func hasMetamagic(sheet *CharacterSheet) bool {
	return slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == FeatureMetamagic })
}

// metamagicEligible names why the option cannot modify the cast, or "".
func metamagicEligible(option string, cast MetamagicCast) string {
	spell := cast.Spell
	area, hasArea := AreaSpellByID(spell.ID)
	_, attacks := AttacksWith(spell.ID, cast.Choice)
	switch option {
	case "heightened-spell":
		if !HeightenedAreaSpell(spell.ID) && !IsHoldSpell(spell.ID) {
			return "heightened-spell is not played on this spell's complete save lifecycle."
		}
	case "careful-spell":
		if !hasArea || area.Ability == "" {
			return spell.Label + " forces no saving throw."
		}
	case "empowered-spell":
		if !attacks && !(hasArea && len(area.Damage) > 0) {
			return spell.Label + " rolls no damage."
		}
		if area.Waits {
			return spell.Label + " rolls no damage as you cast it."
		}
	case "seeking-spell":
		if !attacks {
			return spell.Label + " has no attack roll."
		}
	case "quickened-spell":
		switch {
		case spell.Casting != CastingAction:
			return spell.Label + " does not take an Action to cast."
		case cast.LeveledSpellThisTurn:
			return "You cast a level 1 or higher spell this turn."
		}
	case "distant-spell":
		// The storyteller rules on these with the printed range.
		if _, story := StorySpellByID(spell.ID); story {
			return "Distant Spell is not played on " + spell.Label + " yet."
		}
		if _, supported := DistantSpellRange(spell, spell.RangeFeet); !supported {
			return spell.Label + " has no Touch or distance range that Distant Spell can change."
		}
	case "extended-spell":
		if !extendedConcentrationOwned(spell) && ExtendedRangerEffectSeconds(spell.ID) == 0 && ExtendedOwnedSpellDuration(spell.ID) == 0 && !(spell.ID == PrestidigitationSpell && ExtendedPrestidigitationSeconds(cast.Choice) > 0) {
			return spell.Label + " does not have a supported duration of 1 minute or more."
		}
	case "twinned-spell":
		// These spells share the verified multi-creature Hold reducer.
		// Do not assume another spell's catalogue scaling has a live owner.
		if !IsHoldSpell(spell.ID) {
			return "twinned-spell is not played on this spell's cast."
		}
		if cast.PaidSlot < spell.Level || cast.PaidSlot >= 9 ||
			HoldTargets(spell.ID, cast.PaidSlot+1) != HoldTargets(spell.ID, cast.PaidSlot)+1 {
			return spell.Label + " affects no additional creature with this slot."
		}
	case "transmuted-spell":
		return transmutedReason(cast)
	case "subtle-spell":
	default:
		return option + " is not played."
	}
	return metamagicPlayedOn(option, spell.ID)
}

// Only these admitted spells have verified duration consumers that read the
// same saved Concentration instance. Other active writers can have independent
// encounter timers; a catalogue duration alone must not authorize extension.
func extendedConcentrationOwned(spell CohortSpell) bool {
	switch spell.ID {
	case BlurSpell, FogCloudSpell, ControlWeatherSpell, MoveEarthSpell, FindThePathSpell, SummonDragonSpell:
		return spell.Concentration >= 60
	}
	return false
}

// metamagicLimit is how many ordinary options a casting may take now: one, or
// two with Sorcery Incarnate while Innate Sorcery is active.
func metamagicLimit(sheet *CharacterSheet) int {
	if HasFeature(sheet, FeatureSorceryIncarnate) && innateSorceryOn(sheet) {
		return 2
	}
	return 1
}

// PlanMetamagic prices a combination of known Metamagic options for a casting
// and checks that the points are there. It changes nothing. An option the
// Sorcerer does not know, a repeat, an option that cannot modify the spell,
// more ordinary options than the casting may take and too few Sorcery Points
// each refuse the whole plan.
func PlanMetamagic(b *Build, sheet *CharacterSheet, options []string, cast MetamagicCast) (*MetamagicPlan, error) {
	b = b.sorcererRecord()
	if b == nil || b.Features == nil || !b.Is("sorcerer") || sheet == nil || !IsClassFeatureFixture(sheet) || !hasMetamagic(sheet) {
		return nil, fmt.Errorf("Metamagic needs a Sorcerer of level 2 or more")
	}
	if len(options) == 0 {
		return nil, fmt.Errorf("choose at least one Metamagic option")
	}
	if cast.Spell.ID == "" {
		return nil, fmt.Errorf("Metamagic modifies a spell you cast")
	}
	if cast.QuickenedThisTurn && cast.Spell.Level > 0 {
		return nil, fmt.Errorf("You used Quickened Spell this turn: you can't cast a level 1 or higher spell")
	}
	plan := &MetamagicPlan{RulesVersion: "srd-5.2.1", Spell: cast.Spell.ID, Charges: []MetamagicCharge{}, SourceIDs: []string{metamagicSource}}
	if cast.Waive != "" {
		if !cast.OwnUnspentTurn || fixtureClassLevel(sheet, "sorcerer") != 20 || !HasFeature(sheet, FeatureArcaneApotheosis) || !InnateSorceryActive(sheet) || !slices.Contains(options, cast.Waive) {
			return nil, fmt.Errorf("Arcane Apotheosis requires active Innate Sorcery and an unused waiver on your own turn at Sorcerer level 20.")
		}
		plan.Waived = cast.Waive
		plan.SourceIDs = append(plan.SourceIDs, apotheosisSource)
	}
	ordinary := 0
	for i, option := range options {
		cost, printed := MetamagicCosts[option]
		switch {
		case !printed || !slices.Contains(b.Features.Metamagic, option):
			return nil, fmt.Errorf("Metamagic option %q is not one you know", option)
		case slices.Contains(options[:i], option):
			return nil, fmt.Errorf("%s was already chosen for this spell", option)
		}
		if reason := metamagicEligible(option, cast); reason != "" {
			return nil, fmt.Errorf("%s can't modify this spell: %s", option, reason)
		}
		if !slices.Contains(metamagicStacks, option) {
			ordinary++
		}
		if option == plan.Waived {
			cost = 0
		}
		if option == "transmuted-spell" {
			chosen := *cast.Transmutation
			plan.Transmutation = &chosen
			plan.SourceIDs = append(plan.SourceIDs, "srd-5.2.1:mechanic/sorcerer/metamagic/transmuted-spell/change-that-type-to-one-other-listed-type", "srd-5.2.1:mechanic/sorcerer/metamagic/transmuted-spell/sorcery-point-cost")
		}
		plan.Charges = append(plan.Charges, MetamagicCharge{Option: option, Points: cost})
		plan.Total += cost
		if option == "twinned-spell" {
			plan.EffectiveLevel = cast.PaidSlot + 1
		}
		plan.QuickenedLock = plan.QuickenedLock || option == "quickened-spell"
	}
	if limit := metamagicLimit(sheet); ordinary > limit {
		if limit == 1 {
			return nil, fmt.Errorf("a spell takes one Metamagic option, except Empowered Spell and Seeking Spell")
		}
		return nil, fmt.Errorf("a spell takes two Metamagic options at most, besides Empowered Spell and Seeking Spell")
	}
	plan.Incarnate = ordinary == 2
	plan.PointsBefore, _ = resourceUses(sheet, ResourceSorceryPoints)
	if plan.PointsBefore < plan.Total {
		return nil, fmt.Errorf("these options cost %d Sorcery Points and you have %d", plan.Total, plan.PointsBefore)
	}
	plan.PointsAfter = plan.PointsBefore - plan.Total
	if plan.Incarnate {
		plan.SourceIDs = append(plan.SourceIDs, sorceryIncarnateSource)
	}
	return plan, nil
}

// SpendMetamagicPlan checks the combination again against the sheet's current
// points and spends every option's cost from the Sorcery Points pool, changing
// only b. The caller applies the options' effects to the casting.
func SpendMetamagicPlan(b *Build, sheet *CharacterSheet, options []string, cast MetamagicCast) (*MetamagicPlan, error) {
	plan, err := PlanMetamagic(b, sheet, options, cast)
	if err != nil {
		return nil, err
	}
	b.sorcererRecord().Features.SorceryPointsSpent += plan.Total
	return plan, nil
}

// EmpoweredRoll is the public account of Empowered Spell's rerolls.
type EmpoweredRoll struct {
	RulesVersion string   `json:"rules_version"`
	Rerolled     []int    `json:"rerolled"`
	Before       []int    `json:"before"`
	After        []int    `json:"after"`
	Total        int      `json:"total"`
	SourceIDs    []string `json:"source_ids"`
}

// EmpowerRolls rerolls up to the Charisma modifier (at least 1) of a spell's
// damage dice, at the indices the Sorcerer names, and keeps the new rolls. The
// plan must hold Empowered Spell for this spell; a repeated or out-of-range
// index, too many dice and a plan without the option each refuse the reroll.
// It changes nothing and returns the new rolls.
func EmpowerRolls(sheet *CharacterSheet, plan *MetamagicPlan, rolls []int, sides int, indices []int, dice Dice) (*EmpoweredRoll, error) {
	if sheet == nil || plan == nil || dice == nil || sides < 2 || !slices.ContainsFunc(plan.Charges, func(c MetamagicCharge) bool { return c.Option == "empowered-spell" }) {
		return nil, fmt.Errorf("Empowered Spell is not part of this casting")
	}
	limit := max(1, sheet.Abilities["charisma"].Modifier.Value)
	if len(indices) < 1 || len(indices) > limit || len(indices) > len(rolls) {
		return nil, fmt.Errorf("reroll from 1 to %d of the spell's damage dice", min(limit, len(rolls)))
	}
	after, rerolled := slices.Clone(rolls), []int{}
	for i, index := range indices {
		if index < 0 || index >= len(rolls) || slices.Contains(indices[:i], index) {
			return nil, fmt.Errorf("choose distinct damage dice among the spell's %d", len(rolls))
		}
		n := dice.Intn(sides)
		if n < 0 || n >= sides {
			return nil, fmt.Errorf("invalid damage die")
		}
		after[index] = n + 1
		rerolled = append(rerolled, index)
	}
	total := 0
	for _, r := range after {
		total += r
	}
	return &EmpoweredRoll{RulesVersion: "srd-5.2.1", Rerolled: rerolled, Before: slices.Clone(rolls), After: after, Total: total, SourceIDs: []string{metamagicSource}}, nil
}

// Cost returns the priced points for a selected option, including waivers.
func (p *MetamagicPlan) Cost(option string) int {
	for _, c := range p.Charges {
		if c.Option == option {
			return c.Points
		}
	}
	return 0
}
