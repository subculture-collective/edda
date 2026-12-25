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
	// A push moves its target over the ground, and a free move the one that makes it.
	if err := e.ForcefulPush(10); err != nil {
		t.Fatal(err)
	}
	if err := e.Push(); err != nil {
		t.Fatal(err)
	}
	if moved := e.Shove(EncounterRetreat, 5); moved != 5 {
		t.Fatalf("shoved %d feet", moved)
	}
	if moved := e.Blast(n, 10); moved != 10 {
		t.Fatalf("blown %d feet", moved)
	}
	if err := e.FreeMove(EncounterApproach, 10, "Tactical Shift"); err != nil {
		t.Fatal(err)
	}
	if got := e.TakeTravel(); !slices.Equal(got, []Travel{{n, 10}, {n, 5}, {n, 5}, {n, 10}, {p, 10}}) {
		t.Fatalf("pushes and a free move: %v", got)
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
