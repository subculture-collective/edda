package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Hurl Through Hell on the encounter (SRD 5.2.1 PDF p. 76; adapted, see
// Attribution).

// Hurl sends holder through the Lower Planes: it is away, and the Incapacitated
// instance the engine already applied ends at the end of the warlock's next
// turn, when it comes back. Its space ruling is kept unchanged while it is
// away, so it returns to the space it left; this encounter declares no other
// creature's position, so nothing can occupy that space meanwhile. When the
// condition couldn't be applied (immunity), the creature still leaves and
// comes back at the same moment.
func (e *Encounter) Hurl(holder, warlock uuid.UUID, instance srd521.ConditionInstance) {
	a := e.actor(holder)
	if a == nil {
		return
	}
	a.HurledBy = warlock
	e.AddTimed(TimedCondition{HolderID: holder, InstanceID: instance.ID, Source: instance.Source, EndsOn: warlock, SkipApplied: true})
	e.EndGrapples()
}

// Hurled reports an actor that Hurl Through Hell sent away.
func (e *Encounter) Hurled(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && a.HurledBy != uuid.Nil
}

// Away reports an actor that Hurl Through Hell, Banishment or Maze sent away, that a
// fissure swallowed or that True Polymorph made an object of, or that an Antimagic Field
// keeps out of being: no one can target it.
func (e *Encounter) Away(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && (a.HurledBy != uuid.Nil || a.Banished != "" || a.Depth > 0 || a.Player && e.Blinked || a.Shape.IsObject() || a.winked())
}
