package combat

import (
	"testing"

	"github.com/google/uuid"
)

func TestGoliathHitWindow(t *testing.T) {
	p, n, attack := uuid.New(), uuid.New(), uuid.New()
	e, err := NewEncounter(EncounterActor{ID: p, HP: 12, MaxHP: 12}, EncounterActor{ID: n, HP: 20, MaxHP: 20}, 0, fixedEncounterDice(9))
	if err != nil {
		t.Fatal(err)
	}
	if e.GiantHit(n) != nil {
		t.Fatal("a hit before any")
	}
	e.OpenGiantHit(attack, n, false)
	e.OpenGiantHit(attack, n, true)
	e.ClearGiantHits(attack)
	// Each hit of one action takes its own use, the Critical Hit first.
	if hit, err := e.TakeGiantHit(n); err != nil || !hit.Critical {
		t.Fatalf("first: %+v %v", hit, err)
	}
	if hit, err := e.TakeGiantHit(n); err != nil || hit.Critical || e.GiantHits != nil {
		t.Fatalf("second: %+v %v", hit, err)
	}
	if _, err := e.TakeGiantHit(n); err == nil {
		t.Fatal("a third use on two hits")
	}
	e.OpenGiantHit(attack, n, false)
	e.ClearGiantHits(uuid.New())
	if e.GiantHit(n) != nil || e.GiantPaused() {
		t.Fatal("another action kept the window")
	}
}

func TestFrostsChillLastsToTheGoliathsNextTurn(t *testing.T) {
	p, n := uuid.New(), uuid.New()
	e, err := NewEncounter(EncounterActor{ID: p, HP: 12, MaxHP: 12}, EncounterActor{ID: n, HP: 20, MaxHP: 20}, 0, fixedEncounterDice(9))
	if err != nil {
		t.Fatal(err)
	}
	e.Chill(n, p)
	e.Chill(n, p)
	e.Advance()
	if e.Active().ID != n || e.Budget.Movement != 20 {
		t.Fatalf("chilled movement %d", e.Budget.Movement)
	}
	e.Advance()
	e.Advance()
	if e.Active().ID != n || e.Budget.Movement != 30 {
		t.Fatalf("movement after the Goliath's turn %d", e.Budget.Movement)
	}
}

func TestLargeFormChangesSpeedInTheEncounter(t *testing.T) {
	p, n := uuid.New(), uuid.New()
	e, err := NewEncounter(EncounterActor{ID: p, HP: 12, MaxHP: 12, Speed: 35, Size: "medium"}, EncounterActor{ID: n, HP: 20, MaxHP: 20}, 0, fixedEncounterDice(9))
	if err != nil {
		t.Fatal(err)
	}
	before := e.Budget.Movement
	e.SetLargeForm(true, false)
	e.SetLargeForm(true, false)
	if a := e.actor(p); a.Speed != 45 || a.Size != "large" || e.Budget.Movement != before+10 {
		t.Fatalf("large: %+v, movement %d", a, e.Budget.Movement)
	}
	e.SetLargeForm(false, false)
	if a := e.actor(p); a.Speed != 35 || a.Size != "medium" || e.Budget.Movement != before {
		t.Fatalf("medium again: %+v, movement %d", a, e.Budget.Movement)
	}
}
