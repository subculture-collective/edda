package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Earthquake in a fight. A creature that falls into a fissure is out of everyone's reach
// and sight until it has climbed back out.

// Swallow drops creature id into a fissure of this depth. Its space ruling is kept, so it
// comes back to the edge of the place it left.
func (e *Encounter) Swallow(id uuid.UUID, depth int) {
	a := e.actor(id)
	if a == nil || depth <= 0 {
		return
	}
	a.Depth = depth
	e.unseat(id)
	e.leave(id)
	e.drag(id)
	a.Beside = uuid.Nil
	e.EndGrapples()
}

// Swallowed reports a creature that is down in a fissure.
func (e *Encounter) Swallowed(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && a.Depth > 0
}

// Shaken reports a creature that a tremor can throw down: it is on the ground, or at the
// bottom of a fissure.
func (e *Encounter) Shaken(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && a.Height == 0 && (a.HP > 0 || a.Player) && (a.Depth > 0 || !e.Away(id))
}

// ClimbOut has the active creature climb toward the edge of the fissure that it is in. It
// stands up first, and dashes when its movement isn't enough. It returns how far it climbed
// and whether the turn is over: it is still down there, or its action went into the climb.
func (e *Encounter) ClimbOut() (feet int, spent bool) {
	a := e.Active()
	if a.Depth <= 0 {
		return 0, false
	}
	if actorSpeed(*a) == 0 {
		return 0, true
	}
	if a.IsProne() && e.Spend(a.ID, EncounterStand) != nil {
		return 0, true
	}
	feet = min(e.climbs(1), a.Depth)
	if feet < a.Depth && !e.Budget.Dazed && e.Spend(a.ID, EncounterDash) == nil {
		feet, spent = min(e.climbs(2), a.Depth), true
	}
	if e.free(a) > 0 {
		e.Budget.Movement -= feet
	} else {
		e.Budget.Movement -= 2 * feet
	}
	if a.Depth -= feet; a.Depth == 0 {
		e.Refocus()
	}
	return feet, spent || a.Depth > 0
}

// climbs is how far up the active creature can climb with the movement it has left, after
// it has taken its Speed so many times: each foot costs 2 feet without a Climb Speed.
func (e *Encounter) climbs(speeds int) int {
	left, err := e.MovementLeft()
	if err != nil {
		return 0
	}
	if free := e.free(e.Active()); free > 0 {
		return max(0, min(left, free*speeds))
	}
	return max(0, left/2)
}

// free is the Climb or Fly Speed of a foe, which takes it up a wall at no extra cost.
func (e *Encounter) free(a *EncounterActor) int {
	block := e.RosterOf(a.ID)
	if block == nil {
		return 0
	}
	m, err := block.Record()
	if err != nil {
		return 0
	}
	return max(m.Speeds["climb"], m.Speeds["fly"])
}

// Trapped is the rubble or the ice that holds the active creature, or nil.
func (e *Encounter) Trapped() *srd521.ConditionInstance {
	for _, i := range e.Active().Instances {
		if i.Condition == srd521.ConditionRestrained && srd521.TrappedDC(i) > 0 || srd521.HeldGear(i) != "" && i.Condition != srd521.ConditionManacled {
			return &i
		}
	}
	return nil
}
