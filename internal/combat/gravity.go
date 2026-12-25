package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Reverse Gravity in a fight. Whoever stands in its area falls up to its top, unless it
// holds on to something fixed. The top is a ceiling, which it strikes and can walk on, or
// the end of the area 100 feet up, where it hangs in the air.

// reversal is the player's Reverse Gravity that lasts, or nil.
func (e *Encounter) reversal() *SpellZone {
	if e.Zone == nil || e.Zone.Spell != srd521.ReverseGravitySpell {
		return nil
	}
	return e.Zone
}

// reversed reports a creature that Reverse Gravity pulls up.
func (e *Encounter) reversed(id uuid.UUID) bool {
	z := e.reversal()
	return z != nil && slices.Contains(z.Members, id) && !slices.Contains(z.Spared, id)
}

// holdsOn reports a creature that holds on to something fixed under Reverse Gravity.
func (e *Encounter) holdsOn(id uuid.UUID) bool {
	z := e.reversal()
	return z != nil && slices.Contains(z.Members, id) && slices.Contains(z.Spared, id)
}

// ceiled reports a creature that Reverse Gravity presses against a ceiling, which is its
// ground for now.
func (e *Encounter) ceiled(a *EncounterActor) bool {
	return e.reversed(a.ID) && e.Zone.Top < srd521.ReverseGravityHeight && a.Height == e.Zone.Top
}

// Rising are the living creatures that Reverse Gravity takes up to its top: those that
// don't fly and aren't there yet.
func (e *Encounter) Rising() []uuid.UUID {
	out := []uuid.UUID{}
	for i := range e.Actors {
		if a := &e.Actors[i]; e.reversed(a.ID) && (a.HP > 0 || a.Player) && a.Height < e.Zone.Top && !e.flies(a) && !e.Away(a.ID) {
			out = append(out, a.ID)
		}
	}
	return out
}

// KeepTop keeps the top of a live Reverse Gravity as the storyteller rules it.
func (e *Encounter) KeepTop(top int) {
	z := e.reversal()
	if z == nil || top <= 0 {
		return
	}
	z.Top = top
	for _, a := range e.Actors {
		if e.reversed(a.ID) && a.Height > top {
			e.Raise(a.ID, top)
		}
	}
}

// StartAloft is how a fight starts in the area of a Reverse Gravity: whoever it pulls up is
// at its top already.
func (e *Encounter) StartAloft(top int) {
	e.KeepTop(top)
	for _, id := range e.Rising() {
		e.Raise(id, top)
	}
}

// unseat ends the ride of a creature that leaves the ground, or that is carried off from
// under its rider.
func (e *Encounter) unseat(id uuid.UUID) {
	if e.Mount == nil || e.Mount.Rider == uuid.Nil || id != e.Mount.Rider && id != e.Mount.Horse {
		return
	}
	next := *e.Mount
	if horse := e.actor(next.Horse); horse != nil && next.Controlled {
		horse.Initiative = next.OriginalInitiative
	}
	next.Rider, next.Controlled = uuid.Nil, false
	e.Mount = &next
}
