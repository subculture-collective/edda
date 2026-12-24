package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// A player whom magic takes away is free of whoever held them, and the fight is
// over without anyone defeated.
func TestDepartEndsTheFightAndTheHold(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	addInstance(t, e.actor(p), grapple(n, "held", srd521.GrappleHandMain))
	e.Depart()
	if e.Status != "completed" || !e.Departed || e.Defeated() || len(e.actor(p).Instances) != 0 {
		t.Fatalf("status %s, departed %v, held by %+v", e.Status, e.Departed, e.actor(p).Instances)
	}
	if foes, err := e.DefeatedExperience(); err != nil || len(foes) != 0 {
		t.Fatal("leaving a fight gave Experience")
	}
}

func TestSpendPassage(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if err := e.SpendPassage(n, false); err == nil {
		t.Fatal("the passage is the active player's")
	}
	if err := e.SpendPassage(p, false); err != nil || e.Budget.Movement != 25 {
		t.Fatalf("a step costs 5 feet: %v, %d left", err, e.Budget.Movement)
	}
	if err := e.SpendPassage(p, true); err != nil || e.Budget.Movement != 15 || e.Budget.Moved != 0 {
		t.Fatalf("a stride costs 10 feet: %v, %d left", err, e.Budget.Movement)
	}
	if err := e.SpendPassage(p, true); err == nil || e.Budget.Movement != 15 {
		t.Fatalf("a second stride in one turn: %d left", e.Budget.Movement)
	}
	e.Advance()
	e.Advance()
	if err := e.SpendPassage(p, true); err != nil {
		t.Fatalf("a stride on the next turn: %v", err)
	}
	e.Budget.Movement = 5
	e.Budget.StrideUsed = false
	if err := e.SpendPassage(p, true); err == nil || e.Budget.StrideUsed {
		t.Fatal("a stride without the movement for it")
	}
	addInstance(t, e.actor(p), srd521.ConditionInstance{ID: "s", Condition: srd521.ConditionStunned})
	if err := e.SpendPassage(p, false); err == nil {
		t.Fatal("a Stunned player stepped through")
	}
}
