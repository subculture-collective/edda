package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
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

// Whether a caster stands beside its spectral pack holds until that caster moves.
func TestSpectralPackCountsItsCastersSteps(t *testing.T) {
	e, p, n := meleeEncounter(t, 60)
	e.Zone = &SpellZone{Spell: srd521.ConjureAnimalsSpell, CasterID: p}
	before := e.Zone
	for i, move := range []func() error{
		func() error { return e.Spend(p, EncounterMove) },
		func() error { return e.Spend(p, EncounterRetreat) },
		func() error { return e.TeleportTo(map[uuid.UUID]int{n: 30}) },
	} {
		if err := move(); err != nil || e.Zone.Steps != i+1 {
			t.Fatalf("move %d: %v, %d steps", i+1, err, e.Zone.Steps)
		}
	}
	if before.Steps != 0 {
		t.Fatal("a copy of the fight counted the steps too")
	}
	e.Advance()
	if err := e.Spend(n, EncounterApproach); err != nil || e.Zone.Steps != 3 {
		t.Fatalf("another creature: %v, %d steps", err, e.Zone.Steps)
	}
	e.Zone.Spell = srd521.MoonbeamSpell
	e.Advance()
	if err := e.Spend(p, EncounterMove); err != nil || e.Zone.Steps != 3 {
		t.Fatalf("another area: %v, %d steps", err, e.Zone.Steps)
	}
}
