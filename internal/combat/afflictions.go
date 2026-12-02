package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Affliction is one creature's condition from a spell that lasts a fixed span
// without Concentration (Blindness/Deafness, Charm Person, Charm Monster). The
// condition instance itself is on the actor; this record says what ends it.
// EndsRound and EndsTurn name the turn at which the span has run out.
type Affliction struct {
	CastID     string    `json:"cast_id"`
	Spell      string    `json:"spell"`
	CasterID   uuid.UUID `json:"caster_id"`
	TargetID   uuid.UUID `json:"target_id"`
	InstanceID string    `json:"instance_id"`
	Source     string    `json:"source"`
	// Ability is the save at the end of each of the target's turns, or empty
	// for none; DC is the caster's spell save DC and is never shown.
	Ability string `json:"ability,omitempty"`
	DC      int    `json:"dc,omitempty"`
	// DamageEnds marks a spell the caster's damage ends on this target.
	DamageEnds bool `json:"damage_ends,omitempty"`
	// Concentration marks a spell that lasts only while the caster concentrates
	// on this cast.
	Concentration bool `json:"concentration,omitempty"`
	EndsRound     int  `json:"ends_round"`
	EndsTurn      int  `json:"ends_turn"`
}

// StartAffliction records one affliction the engine has applied, which lasts
// rounds from now. A newer one for the same cast and creature replaces the older.
func (e *Encounter) StartAffliction(a Affliction, rounds int) {
	e.Afflictions = slices.DeleteFunc(e.Afflictions, func(o Affliction) bool { return o.CastID == a.CastID && o.TargetID == a.TargetID })
	a.EndsRound, a.EndsTurn = e.Round+rounds, e.Turn
	e.Afflictions = append(e.Afflictions, a)
}

// EndAffliction ends one creature's affliction from one cast and only it: its
// own instance goes, and any other source of the condition stays. It returns
// the record, or nil when the spell was not on the creature.
func (e *Encounter) EndAffliction(target uuid.UUID, castID string) *Affliction {
	i := slices.IndexFunc(e.Afflictions, func(a Affliction) bool { return a.TargetID == target && a.CastID == castID })
	if i < 0 {
		return nil
	}
	a := e.Afflictions[i]
	e.Afflictions = slices.Delete(slices.Clone(e.Afflictions), i, i+1)
	if actor := e.actor(target); actor != nil {
		actor.Conditions, _ = actor.Without(func(c srd521.ConditionInstance) bool { return c.ID == a.InstanceID && c.Source == a.Source })
	}
	return &a
}

// ExpireAfflictions ends the afflictions whose span has run out at the turn that
// has just started, and returns them.
func (e *Encounter) ExpireAfflictions() []Affliction {
	var due []Affliction
	for _, a := range e.Afflictions {
		if e.Round > a.EndsRound || (e.Round == a.EndsRound && e.Turn >= a.EndsTurn) {
			due = append(due, a)
		}
	}
	for _, a := range due {
		e.EndAffliction(a.TargetID, a.CastID)
	}
	return due
}

// AfflictionsOn lists the repeating-save afflictions on a creature.
func (e *Encounter) AfflictionsOn(target uuid.UUID) []Affliction {
	var out []Affliction
	for _, a := range e.Afflictions {
		if a.TargetID == target && a.Ability != "" {
			out = append(out, a)
		}
	}
	return out
}

// EndConcentrationAfflictions ends every affliction that needs the caster's
// concentration, except those of the cast keep (empty keeps none), and returns
// them. Only each spell's own instance goes.
func (e *Encounter) EndConcentrationAfflictions(keep string) []Affliction {
	if e == nil {
		return nil
	}
	var ended []Affliction
	for _, a := range slices.Clone(e.Afflictions) {
		if a.Concentration && (keep == "" || a.CastID != keep) {
			if gone := e.EndAffliction(a.TargetID, a.CastID); gone != nil {
				ended = append(ended, *gone)
			}
		}
	}
	return ended
}

// EndOnDamage ends, on a creature the caster's damage hurt, every spell that
// damage ends, and returns them. Only the spell's own instance goes.
func (e *Encounter) EndOnDamage(target uuid.UUID) []Affliction {
	if e == nil || e.Status != "active" {
		return nil
	}
	var ended []Affliction
	for _, a := range slices.Clone(e.Afflictions) {
		if a.TargetID == target && a.DamageEnds {
			if gone := e.EndAffliction(a.TargetID, a.CastID); gone != nil {
				ended = append(ended, *gone)
			}
		}
	}
	return ended
}

// healBlock is the Timed record of a Chill Touch hit: its holder can't regain
// Hit Points until the end of the caster's next turn.
const healBlock = "chill-touch-no-healing"

// BlockHealing stops target regaining Hit Points until the end of caster's next
// turn.
func (e *Encounter) BlockHealing(target, caster uuid.UUID) {
	e.AddTimed(TimedCondition{HolderID: target, InstanceID: healBlock, Source: srd521.ChillTouchSource, EndsOn: caster, SkipApplied: true})
}

// HealingBlocked reports a creature a Chill Touch keeps from regaining Hit
// Points.
func (e *Encounter) HealingBlocked(target uuid.UUID) bool {
	return e != nil && e.Status == "active" && slices.ContainsFunc(e.Timed, func(t TimedCondition) bool {
		return t.HolderID == target && t.InstanceID == healBlock && t.Source == srd521.ChillTouchSource
	})
}
