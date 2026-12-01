package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// SpellZone is the caster's live Insect Plague or Sleet Storm in the encounter.
// Its membership is the caster's ruled area, narrowed to the encounter's
// actors, and is synced whenever an action is confirmed. The caster's saved
// Concentration owns the cast: when it ends, so does the zone.
type SpellZone struct {
	CastID   string      `json:"cast_id"`
	Spell    string      `json:"spell"`
	CasterID uuid.UUID   `json:"caster_id"`
	Slot     int         `json:"slot"`
	Members  []uuid.UUID `json:"members"`
	// Saved maps a creature to the turn of its last save, so a zone forces
	// one save per creature per turn.
	Saved map[string]string `json:"saved,omitempty"`
}

// SpellHail is Ice Storm's Difficult Terrain, which lasts until the end of the
// caster's next turn. Round and Turn name the turn it was cast on.
type SpellHail struct {
	CasterID uuid.UUID   `json:"caster_id"`
	Members  []uuid.UUID `json:"members"`
	Round    int         `json:"round"`
	Turn     int         `json:"turn"`
}

// Sleep stages: Incapacitated until the end of the target's next turn, then
// Unconscious for the duration.
const (
	SleepIncapacitated = "incapacitated"
	SleepUnconscious   = "unconscious"
)

// SleepEffect is the caster's live Sleep on one actor. Its condition instances
// are on the actor; the caster's Concentration owns the cast.
type SleepEffect struct {
	CastID   string    `json:"cast_id"`
	CasterID uuid.UUID `json:"caster_id"`
	TargetID uuid.UUID `json:"target_id"`
	DC       int       `json:"dc"`
	Stage    string    `json:"stage"`
}

func sleepInstance(castID, condition string) srd521.ConditionInstance {
	return srd521.ConditionInstance{ID: "sleep:" + castID + ":" + condition, Condition: condition, Source: srd521.SleepSource}
}

func (e *Encounter) actor(id uuid.UUID) *EncounterActor {
	for i := range e.Actors {
		if e.Actors[i].ID == id {
			return &e.Actors[i]
		}
	}
	return nil
}

// Slow takes feet of Speed from target until the start of caster's next turn.
// Two slows from one spell don't stack.
func (e *Encounter) Slow(target, caster uuid.UUID, feet int) {
	if a := e.actor(target); a != nil {
		a.SlowedFeet, a.SlowedBy = feet, caster
	}
}

// DenyOpportunity stops target making Opportunity Attacks until the start of
// its next turn.
func (e *Encounter) DenyOpportunity(target uuid.UUID) {
	if a := e.actor(target); a != nil {
		a.NoOpportunity = true
	}
}

// CanOpportunityAttack reports whether the actor may take an Opportunity
// Attack, as far as spells decide it.
func (e *Encounter) CanOpportunityAttack(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && !a.NoOpportunity
}

// clearTurnStart ends the effects that last until the start of the active
// actor's turn. It runs before the turn's budget is set.
func (e *Encounter) clearTurnStart() {
	active := e.Active().ID
	for i := range e.Actors {
		if e.Actors[i].SlowedBy == active {
			e.Actors[i].SlowedFeet, e.Actors[i].SlowedBy = 0, uuid.Nil
		}
	}
	e.Active().NoOpportunity = false
}

// Difficult reports Difficult Terrain under the actor from a live zone or
// hail. The fixture has no positions, so the rulings name who stands in it.
func (e *Encounter) Difficult(id uuid.UUID) bool {
	return (e.Zone != nil && slices.Contains(e.Zone.Members, id)) || (e.Hail != nil && slices.Contains(e.Hail.Members, id))
}

// EndHail ends Ice Storm's terrain once the end of the caster's next turn has
// come: the caster's turn that is not the one it was cast on.
func (e *Encounter) EndHail() {
	if e.Hail != nil && e.Active().ID == e.Hail.CasterID && (e.Round != e.Hail.Round || e.Turn != e.Hail.Turn) {
		e.Hail = nil
	}
}

// StartSleep makes target Incapacitated through Sleep's source-bound instance.
func (e *Encounter) StartSleep(target uuid.UUID, effect SleepEffect) error {
	a := e.actor(target)
	if a == nil || a.Player || e.Sleep != nil {
		return fmt.Errorf("Sleep needs the encounter's other creature and no Sleep already live")
	}
	after, err := a.WithInstance(sleepInstance(effect.CastID, srd521.ConditionIncapacitated))
	if err != nil {
		return err
	}
	a.Conditions = after
	effect.TargetID, effect.Stage = target, SleepIncapacitated
	e.Sleep = &effect
	return nil
}

// FallAsleep replaces Sleep's Incapacitated instance with Unconscious, which
// also makes the actor Prone.
func (e *Encounter) FallAsleep() error {
	if e.Sleep == nil || e.Sleep.Stage != SleepIncapacitated {
		return fmt.Errorf("no Sleep is waiting for its second save")
	}
	a := e.actor(e.Sleep.TargetID)
	if a == nil {
		return fmt.Errorf("the sleeper is not in this encounter")
	}
	after, _ := a.Without(func(i srd521.ConditionInstance) bool { return i.Source == srd521.SleepSource })
	after.Prone = true
	after, err := after.WithInstance(sleepInstance(e.Sleep.CastID, srd521.ConditionUnconscious))
	if err != nil {
		return err
	}
	a.Conditions = after
	e.Sleep.Stage = SleepUnconscious
	return nil
}

// EndSleep ends Sleep on its target and only Sleep: its instances go, and any
// other Unconscious or Incapacitated source stays. It reports whether a Sleep
// ended, and the target.
func (e *Encounter) EndSleep() (uuid.UUID, bool) {
	if e.Sleep == nil {
		return uuid.Nil, false
	}
	target := e.Sleep.TargetID
	if a := e.actor(target); a != nil {
		a.Conditions, _ = a.Without(func(i srd521.ConditionInstance) bool { return i.Source == srd521.SleepSource })
	}
	e.Sleep = nil
	return target, true
}

// WakeOnDamage ends Sleep on id if it is the sleeper. Damage ends the spell on
// its target.
func (e *Encounter) WakeOnDamage(id uuid.UUID) bool {
	if e == nil || e.Sleep == nil || e.Sleep.TargetID != id {
		return false
	}
	_, ended := e.EndSleep()
	return ended
}

// Teleport moves the player to a space whose distance from the other actor is
// feet, without provoking anything, and ends grapples that no longer reach.
func (e *Encounter) Teleport(feet int) error {
	if e.Space == nil || e.Space.DistanceFeet == nil {
		return fmt.Errorf("Clarify spatial facts before teleporting.")
	}
	space := *e.Space
	space.DistanceFeet = &feet
	if err := space.Validate(); err != nil {
		return err
	}
	e.Space = &space
	e.EndGrapples()
	return nil
}
