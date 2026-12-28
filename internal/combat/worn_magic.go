package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Wear gives the actor what its magic items do now. Boots of Speed that start or stop
// on its own turn change the movement it has left.
func (e *Encounter) Wear(id uuid.UUID, worn srd521.WornMagic) {
	a := e.actor(id)
	if a == nil || a.Worn == worn {
		return
	}
	before := actorSpeed(*a)
	a.Worn = worn
	if e.Status == "active" && e.Active().ID == id && !e.Budget.SpeedZero {
		e.Budget.Movement = max(0, e.Budget.Movement+actorSpeed(*a)-before)
	}
}

// displaced reports an actor whose Cloak of Displacement works now: not once it has
// taken damage, until its next turn, and not while its Speed is 0.
func (a EncounterActor) displaced() bool {
	return a.Worn.Displaced && !a.DisplacementOff && actorSpeed(a) > 0
}

// StopDisplacement notes damage to the actor, which stops its Cloak of Displacement
// until the start of its next turn.
func (e *Encounter) StopDisplacement(id uuid.UUID) {
	if a := e.actor(id); a != nil && a.Worn.Displaced {
		a.DisplacementOff = true
	}
}

// QuickNote says for a preview what the player's Boots of Speed do to an Opportunity
// Attack, or "".
func (e *Encounter) QuickNote() string {
	if !e.player().Worn.Quick {
		return ""
	}
	return ", with Disadvantage (" + srd521.SpeedBootsDisadvantage + ")"
}
