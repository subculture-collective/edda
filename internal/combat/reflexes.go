package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Reflexes is a Thief's second turn in the first round, at its Initiative minus 10
// (Thief's Reflexes, SRD 5.2.1 p. 64; adapted, see Attribution).
type Reflexes struct {
	// Running says the turn in progress is the second one.
	Running bool `json:"running,omitempty"`
	// After is Encounter.Extra for the turns that follow it.
	After int `json:"after,omitempty"`
}

// GrantReflexes gives the player the second turn in the first round.
func (e *Encounter) GrantReflexes() { e.Reflexes = &Reflexes{} }

// playerPlace is the player's place in the turn order.
func (e *Encounter) playerPlace() int {
	return slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.Player })
}

// reflexPlace is the place of the first creature that acts after the player's second
// turn, or the number of creatures when it closes the round. Equal totals put the
// player first, as everywhere in the turn order.
func (e *Encounter) reflexPlace() int {
	p := e.playerPlace()
	for i := p + 1; i < len(e.Actors); i++ {
		if e.Actors[i].Initiative <= e.Actors[p].Initiative-srd521.ThiefReflexesOffset {
			return i
		}
	}
	return len(e.Actors)
}

// ActsAgain reports that a creature's next turn is its second in this first round.
func (e *Encounter) ActsAgain(id uuid.UUID) bool {
	r, p := e.Reflexes, e.playerPlace()
	return r != nil && !r.Running && e.Round == 1 && p >= 0 && e.Actors[p].ID == id && e.Turn >= p
}

// startReflexes starts the second turn when its Initiative count has come: the
// creature that has just acted is the last one before it.
func (e *Encounter) startReflexes() bool {
	p := e.playerPlace()
	if p < 0 || !e.ActsAgain(e.Actors[p].ID) || e.Turn+1 < e.reflexPlace() {
		return false
	}
	// Extra keeps this turn apart from the first one, and the turns in sequence.
	e.Reflexes = &Reflexes{Running: true, After: e.Extra + 1}
	e.Extra += e.Turn + 1 - p
	e.Turn = p
	// What lasts until the start of the player's next turn ends here, not a round later.
	e.TurnEffects = slices.Clone(e.TurnEffects)
	for i, t := range e.TurnEffects {
		if (t.Kind == TurnEffectShield || t.Kind == TurnEffectSmiteProtection) && t.TargetID == e.Actors[p].ID {
			e.TurnEffects[i].EndsRound, e.TurnEffects[i].EndsTurn = e.Round, p
		}
	}
	return true
}

// endReflexes puts the turn order back where the second turn came in.
func (e *Encounter) endReflexes() {
	if r := e.Reflexes; r != nil && r.Running {
		e.Turn, e.Extra, e.Reflexes = e.reflexPlace()-1, r.After, nil
	}
}

// SecondTurn reports that the turn in progress is a Thief's second in the first round.
func (e *Encounter) SecondTurn() bool { return e.Reflexes != nil && e.Reflexes.Running }

// nextTurnEnds is the moment the next turn of the creature at place is over, the one in
// progress not counted: the start of the turn after it, as a round and a place.
func (e *Encounter) nextTurnEnds(place int) (round, turn int) {
	round, turn = e.Round, place+1
	switch {
	case e.ActsAgain(e.Actors[place].ID):
		turn = e.reflexPlace()
	case place <= e.Turn:
		round++
	}
	if turn == len(e.Actors) {
		return round + 1, 0
	}
	return round, turn
}

// thisTurnEnds is the moment the turn in progress is over.
func (e *Encounter) thisTurnEnds() (round, turn int) {
	turn = e.Turn + 1
	if e.SecondTurn() {
		turn = e.reflexPlace()
	}
	if turn == len(e.Actors) {
		return e.Round + 1, 0
	}
	return e.Round, turn
}
