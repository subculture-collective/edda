package combat

import (
	"testing"

	"github.com/google/uuid"
)

// #1550: Investment of the Chain Master answers a hit that waits against the familiar with the
// Warlock's Reaction, once, and only on another creature's turn.
func TestSpendFamiliarWard(t *testing.T) {
	player := uuid.New()
	fight := func(available, pending, ownTurn bool) *Encounter {
		e := &Encounter{Status: "active", Actors: []EncounterActor{{ID: player, Player: true, HP: 10}, {ID: uuid.New(), HP: 10}}, Reaction: &ReactionState{Available: available}}
		if !ownTurn {
			e.Turn = 1
		}
		if pending {
			e.Reaction.Pending = &ReactionTrigger{ID: uuid.New(), FamiliarWard: &FamiliarWardTrigger{}}
		}
		return e
	}
	e := fight(true, true, false)
	if err := e.SpendFamiliarWard(); err != nil || e.Reaction.Available {
		t.Fatalf("%v %+v", err, e.Reaction)
	}
	for name, e := range map[string]*Encounter{"twice": e, "no Reaction left": fight(false, true, false), "nothing waits": fight(true, false, false), "own turn": fight(true, true, true)} {
		if e.SpendFamiliarWard() == nil {
			t.Errorf("%s was allowed", name)
		}
	}
}
