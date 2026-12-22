package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// #2064: the reduced Speed is what Dash adds and what standing from Prone
// halves. A Speed of 0 stays 0 and can't right itself.
func TestExhaustionSpeedCompositions(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	player(e).Exhaustion = 3
	e.ResetBudget()
	if e.Budget.Movement != 15 {
		t.Fatalf("movement %d, want 15", e.Budget.Movement)
	}
	if err := e.Spend(p, EncounterDash); err != nil || e.Budget.Movement != 30 {
		t.Fatalf("Dash: %d %v", e.Budget.Movement, err)
	}
	player(e).Prone = true
	if err := e.Spend(p, EncounterStand); err != nil || e.Budget.Movement != 23 {
		t.Fatalf("standing: %d %v", e.Budget.Movement, err)
	}

	player(e).Exhaustion, player(e).Speed, player(e).Prone = 5, 20, true
	e.ResetBudget()
	if err := e.Spend(p, EncounterStand); e.Budget.Movement != 0 || err == nil {
		t.Fatalf("stood at Speed 0: %d %v", e.Budget.Movement, err)
	}

	// Grappled keeps Speed 0 at every level; the reduced value returns when the
	// grapple ends.
	player(e).Speed, player(e).Prone = 30, false
	if err := e.Grapple(n, grapple(n, "g", srd521.GrappleHandMain)); err != nil {
		t.Fatal(err)
	}
	for level := range 6 {
		player(e).Exhaustion = level
		e.ResetBudget()
		if e.Budget.Movement != 0 {
			t.Fatalf("grappled at level %d moved %d", level, e.Budget.Movement)
		}
	}
	player(e).Exhaustion = 2
	e.Escape("g")
	e.ResetBudget()
	if e.Budget.Movement != 20 {
		t.Fatalf("after the grapple: %d", e.Budget.Movement)
	}
}

// #2064: a Climb Speed equal to Speed takes the same reduction, so at level 2 a
// Climb Speed of 30 covers 20 feet of wall. Without one the same 20 feet of
// movement covers 10.
func TestExhaustionReducesClimbSpeed(t *testing.T) {
	for climbs, want := range map[bool]int{true: 20, false: 10} {
		e, p, _ := meleeEncounter(t, 30)
		player(e).Exhaustion = 2
		e.ResetBudget()
		climbed := 0
		for ; climbed < 60; climbed += 5 {
			e.SetRuledMovement(climbs)
			if err := e.Spend(p, EncounterMove); err != nil {
				break
			}
		}
		if climbed != want {
			t.Errorf("Climb Speed %t climbed %d feet, want %d", climbs, climbed, want)
		}
	}
}
