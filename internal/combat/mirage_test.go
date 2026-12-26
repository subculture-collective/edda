package combat

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestMirageSlowsAndEvensTheGround(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if e.Difficult(p) || e.MoveCost() != 5 {
		t.Fatal("the ground is clear")
	}
	e.Mirage = &Mirage{Rough: []uuid.UUID{p}}
	if !e.Difficult(p) || e.Difficult(n) || e.MoveCost() != 10 {
		t.Fatalf("rough ground: a step costs %d", e.MoveCost())
	}
	player(e).FreeMovement = true
	if e.Difficult(p) {
		t.Fatal("Freedom of Movement")
	}
	player(e).FreeMovement = false
	// The illusion makes the plants of the place even, and does nothing to another spell.
	e.Mirage = &Mirage{Even: []uuid.UUID{p}}
	e.Tangled = []uuid.UUID{p}
	if e.Difficult(p) || e.MoveCost() != 5 {
		t.Fatal("the plants slow")
	}
	e.Tangled, e.Overgrown = nil, []uuid.UUID{p}
	if e.Thickets(p) || e.MoveCost() != 5 {
		t.Fatal("the thick plants slow")
	}
	e.Hail = &SpellHail{Members: []uuid.UUID{p}}
	if !e.Difficult(p) {
		t.Fatal("the hail is gone")
	}
}

func TestMirageKeepsCreaturesApart(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	feet := 30
	e.Space.DistanceFeet = &feet
	e.Mirage = &Mirage{Beyond: []uuid.UUID{n}}
	if err := e.Spend(p, EncounterApproach); err == nil || !strings.Contains(err.Error(), "The terrain of the Mirage Arcane stands in the way.") || e.Budget.Movement != 30 {
		t.Fatalf("walked up: %v", err)
	}
	if err := e.Spend(p, EncounterRetreat); err != nil || e.DistanceTo(n) != 35 {
		t.Fatalf("walked away: %v", err)
	}
	e.Advance()
	if moved, near, err := e.Approach(5); err != nil || moved != 0 || near || e.TakeBarred() != "Mirage Arcane" {
		t.Fatalf("the foe came %d feet nearer: %v", moved, err)
	}
	// Both on the same side walk as they like.
	e.Mirage.Beyond = append(e.Mirage.Beyond, p)
	if moved, _, err := e.Approach(5); err != nil || moved != 30 {
		t.Fatalf("the foe came %d feet nearer: %v", moved, err)
	}
}
