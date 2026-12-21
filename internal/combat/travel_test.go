package combat

import (
	"slices"
	"testing"
)

// Spike Growth reads the feet each creature has just traveled.
func TestTravelRecordsOnlyGroundMovement(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if err := e.Spend(p, EncounterMove); err != nil {
		t.Fatal(err)
	}
	if got := e.TakeTravel(); !slices.Equal(got, []Travel{{p, 5}}) {
		t.Fatalf("step: %v", got)
	}
	if got := e.TakeTravel(); len(got) != 0 {
		t.Fatalf("taken twice: %v", got)
	}
	// A free move travels too; a push is not the creature's own movement.
	if err := e.ForcefulPush(10); err != nil {
		t.Fatal(err)
	}
	if err := e.FreeMove(EncounterApproach, 10, "Tactical Shift"); err != nil {
		t.Fatal(err)
	}
	if got := e.TakeTravel(); !slices.Equal(got, []Travel{{p, 10}}) {
		t.Fatalf("free move: %v", got)
	}
	// Ending a turn is no movement; the other creature's steps are its own.
	e.Advance()
	if err := e.Spend(n, EncounterRetreat); err != nil {
		t.Fatal(err)
	}
	if got := e.TakeTravel(); !slices.Equal(got, []Travel{{n, 5}}) {
		t.Fatalf("npc step: %v", got)
	}
}
