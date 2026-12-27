package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Exhaustion (SRD 5.2.1 Rules Glossary PDF pp. 180-181; adapted, see
// Attribution). It is the one condition that stacks with itself: each trusted
// gain adds exactly one level and records its source. Levels run 0-6; 0 means
// the condition is absent and 6 is death. Each level takes 2 from every D20
// Test (ability checks, attack rolls, saving throws and Initiative) and 5 feet
// from every Speed. The ledger is saved under ExhaustionKey in a character's
// stats; a character without it has level 0.
const (
	ExhaustionKey      = "srd521_exhaustion"
	ExhaustionMaxLevel = 6
	// DeathByExhaustion is the cause of a death at level 6.
	DeathByExhaustion = "exhaustion"

	exhaustionSource = prefix + "rules-glossary/exhaustion"
	// LongRestExhaustionSource and TirelessExhaustionSource name the rest
	// triggers that remove one level.
	LongRestExhaustionSource = prefix + "rules-glossary/long-rest"
	TirelessExhaustionSource = prefix + "ranger/tireless"
	// GreaterRestorationExhaustion is Greater Restoration's Exhaustion choice,
	// and GreaterRestorationExhaustionSource and RevivifyExhaustionSource the
	// spells that remove one level.
	GreaterRestorationExhaustion       = "exhaustion"
	GreaterRestorationExhaustionSource = prefix + "spells/greater-restoration"
	RevivifyExhaustionSource           = prefix + "spells/revivify"
)

// ExhaustionLevel is one gained level: the gain's own ID (its receipt or
// action), the trusted source that gave it, and whether that source keeps it
// from ordinary removal until its own fact is met (dehydration, malnutrition).
type ExhaustionLevel struct {
	ID           string `json:"id"`
	Source       string `json:"source"`
	NonRemovable bool   `json:"non_removable,omitempty"`
}

// Exhaustion is a character's ledger, oldest level first.
type Exhaustion struct {
	Levels []ExhaustionLevel `json:"levels"`
}

// Level is the Exhaustion level: the number of levels held.
func (e Exhaustion) Level() int { return len(e.Levels) }

// Validate refuses a ledger the rules cannot hold.
func (e Exhaustion) Validate() error {
	if len(e.Levels) > ExhaustionMaxLevel {
		return fmt.Errorf("Exhaustion has no level above %d", ExhaustionMaxLevel)
	}
	for i, l := range e.Levels {
		if l.ID == "" || !strings.HasPrefix(l.Source, trustedSourcePrefix) {
			return fmt.Errorf("an Exhaustion level needs an ID and a trusted source")
		}
		if slices.ContainsFunc(e.Levels[:i], func(o ExhaustionLevel) bool { return o.ID == l.ID }) {
			return fmt.Errorf("Exhaustion level %q is recorded twice", l.ID)
		}
	}
	return nil
}

// DecodeExhaustion strictly reads a character's ledger. Missing is level 0; an
// unknown field or an invalid ledger returns an error.
func DecodeExhaustion(stats []byte) (Exhaustion, error) {
	var envelope map[string]json.RawMessage
	if len(stats) == 0 || json.Unmarshal(stats, &envelope) != nil {
		return Exhaustion{}, nil
	}
	raw := envelope[ExhaustionKey]
	if len(raw) == 0 || string(raw) == "null" {
		return Exhaustion{}, nil
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	var e Exhaustion
	if err := d.Decode(&e); err != nil {
		return Exhaustion{}, fmt.Errorf("this character's Exhaustion is not covered by the supported rules")
	}
	return e, e.Validate()
}

// ExhaustionReceipt records one change to the ledger. It names the levels,
// never another creature's facts.
type ExhaustionReceipt struct {
	RulesVersion string           `json:"rules_version"`
	Source       string           `json:"source"`
	Before       int              `json:"before"`
	After        int              `json:"after"`
	Gained       *ExhaustionLevel `json:"gained,omitempty"`
	Removed      []string         `json:"removed,omitempty"`
	// Died reports the gain that reached level 6.
	Died bool `json:"died,omitempty"`
	// Replay reports a gain whose ID the ledger already holds: nothing changed.
	Replay    bool     `json:"replay,omitempty"`
	SourceIDs []string `json:"source_ids"`
}

// GainExhaustion adds one trusted level. A creature immune to the condition, a
// dead one (level 6) and an untrusted gain are refused. A gain whose ID is
// already held is a replay and changes nothing. Reaching level 6 reports
// Died; the caller records the death in the same transaction.
func GainExhaustion(before Exhaustion, gain ExhaustionLevel, immune bool) (Exhaustion, *ExhaustionReceipt, error) {
	if err := before.Validate(); err != nil {
		return before, nil, err
	}
	r := &ExhaustionReceipt{RulesVersion: "srd-5.2.1", Source: gain.Source, Before: before.Level(), After: before.Level(), SourceIDs: []string{gain.Source, exhaustionSource}}
	if slices.ContainsFunc(before.Levels, func(l ExhaustionLevel) bool { return l.ID == gain.ID }) {
		r.Replay = true
		return before, r, nil
	}
	switch {
	case immune:
		return before, nil, fmt.Errorf("this creature is immune to Exhaustion")
	case before.Level() >= ExhaustionMaxLevel:
		return before, nil, fmt.Errorf("this creature died of Exhaustion; no level is added")
	}
	after := Exhaustion{Levels: append(slices.Clone(before.Levels), gain)}
	if err := after.Validate(); err != nil {
		return before, nil, err
	}
	r.After, r.Gained, r.Died = after.Level(), &gain, after.Level() == ExhaustionMaxLevel
	return after, r, nil
}

// ReduceExhaustion removes exactly one removable level: the most recently
// gained one, an Edda ordering. At level 0, or with only non-removable levels,
// nothing changes and removed is false.
func ReduceExhaustion(before Exhaustion, source string) (Exhaustion, *ExhaustionReceipt, bool) {
	r := &ExhaustionReceipt{RulesVersion: "srd-5.2.1", Source: source, Before: before.Level(), After: before.Level(), SourceIDs: []string{source, exhaustionSource}}
	for i := len(before.Levels) - 1; i >= 0; i-- {
		if !before.Levels[i].NonRemovable {
			r.Removed = []string{before.Levels[i].ID}
			after := Exhaustion{Levels: slices.Delete(slices.Clone(before.Levels), i, i+1)}
			r.After = after.Level()
			return after, r, true
		}
	}
	return before, r, false
}

// RemoveExhaustionSource removes every level the named source gave, as a
// source that removes all of its own levels does (suffocation).
func RemoveExhaustionSource(before Exhaustion, source string) (Exhaustion, *ExhaustionReceipt) {
	r := &ExhaustionReceipt{RulesVersion: "srd-5.2.1", Source: source, Before: before.Level(), SourceIDs: []string{source, exhaustionSource}}
	after := Exhaustion{}
	for _, l := range before.Levels {
		if l.Source == source {
			r.Removed = append(r.Removed, l.ID)
		} else {
			after.Levels = append(after.Levels, l)
		}
	}
	r.After = after.Level()
	return after, r
}

// ExhaustionTerm is the D20 Test term for level: 2 times the level, taken from
// the roll. ok is false at level 0, which adds no term.
func ExhaustionTerm(level int) (Term, bool) {
	if level <= 0 {
		return Term{}, false
	}
	return Term{Label: fmt.Sprintf("Exhaustion level %d", level), Value: -2 * level, SourceID: exhaustionSource}, true
}

// ExhaustionSpeedFeet is how many feet level takes from every Speed.
func ExhaustionSpeedFeet(level int) int { return 5 * max(0, level) }

// withExhaustion adds the sheet's Exhaustion term to a D20 Test modifier.
func withExhaustion(sheet *CharacterSheet, modifier Value) Value {
	terms := append([]Term(nil), modifier.Derivation...)
	if t, ok := ExhaustionTerm(sheet.Exhaustion); ok {
		terms = append(terms, t)
	}
	// A revived character's Raise Dead penalty takes from every D20 Test too.
	if t, ok := RaiseDeadPenaltyTerm(sheet.RaiseDeadPenalty); ok {
		terms = append(terms, t)
	}
	if len(terms) == len(modifier.Derivation) {
		return modifier
	}
	return derived(terms...)
}

// RestExhaustionSource is the rule by which a completed rest removes one Exhaustion
// level, or "": a Long Rest does, and a Short Rest does for a Ranger with Tireless. A
// stopped Long Rest counts as a Short Rest. The older Cleric fixture's rests publish no
// recharge event; their kind says which rest completed.
func RestExhaustionSource(sheet *CharacterSheet, effect *EffectReceipt) string {
	if effect == nil || sheet == nil || sheet.Exhaustion == 0 {
		return ""
	}
	long, short := effect.Kind == LongRest, effect.Kind == ShortRest
	if effect.Recharge != nil {
		long, short = effect.Recharge.Event == LongRestCompleted, effect.Recharge.Event == RestCompleted
	}
	switch {
	case long:
		return LongRestExhaustionSource
	case short && HasFeature(sheet, FeatureTireless):
		return TirelessExhaustionSource
	}
	return ""
}
