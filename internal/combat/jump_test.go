package combat

import "testing"

// A Long Jump costs its feet in movement, and only feet walked right before it make the
// run-up of the full distance.
func TestLongJumpCostAndRunUp(t *testing.T) {
	e, p, _ := meleeEncounter(t, 40)
	spend := func(kind string) {
		t.Helper()
		if err := e.Spend(p, kind); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	jump := func(feet int) error {
		e.PrepareLongJump(feet)
		return e.Spend(p, EncounterJump)
	}
	left := e.Budget.Movement
	spend(EncounterMove)
	if e.RunningStart() {
		t.Fatalf("5 feet make a run-up: %+v", e.Budget)
	}
	spend(EncounterMove)
	if !e.RunningStart() {
		t.Fatalf("10 feet make no run-up: %+v", e.Budget)
	}
	spend(EncounterDodge)
	if e.RunningStart() {
		t.Fatal("the run-up outlasts an action")
	}
	spend(EncounterMove)
	spend(EncounterMove)
	if err := jump(12); err != nil || e.Budget.Movement != left-20-12 || e.RunningStart() {
		t.Fatalf("a 12-foot jump: %v, %+v", err, e.Budget)
	}
	if before := e.Budget; jump(9) == nil || e.Budget != before {
		t.Fatalf("jumped farther than the movement left: %+v", e.Budget)
	}
	if jump(0) == nil {
		t.Fatal("a jump of no feet accepted")
	}
}
