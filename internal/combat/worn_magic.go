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

// TurnMark names a turn of the encounter.
type TurnMark struct {
	Round int `json:"round"`
	Turn  int `json:"turn"`
	Extra int `json:"extra,omitempty"`
}

// Shimmer makes the actor's Robe of Scintillating Colors dazzle until the end of its next
// turn.
func (e *Encounter) Shimmer(id uuid.UUID) {
	if a := e.actor(id); a != nil {
		a.Shimmers = &TurnMark{Round: e.Round, Turn: e.Turn, Extra: e.Extra}
	}
}

// endShimmer ends that at the end of the active actor's turn, but not of the turn in which
// it began.
func (e *Encounter) endShimmer() {
	if a := e.actor(e.Active().ID); a != nil && a.Shimmers != nil && *a.Shimmers != (TurnMark{Round: e.Round, Turn: e.Turn, Extra: e.Extra}) {
		a.Shimmers = nil
	}
}

// dazzled reports an attacker that sees an actor whose robe dazzles.
func (e *Encounter) dazzled(attacker uuid.UUID, a EncounterActor) bool {
	if a.Shimmers == nil {
		return false
	}
	seen, known := e.Sees(attacker.String(), a.ID.String())
	return seen || !known
}

// QuickNote says for a preview what the player's Boots of Speed do to an Opportunity
// Attack, or "".
func (e *Encounter) QuickNote() string {
	if !e.player().Worn.Quick {
		return ""
	}
	return ", with Disadvantage (" + srd521.SpeedBootsDisadvantage + ")"
}
