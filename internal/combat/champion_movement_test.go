package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestChampionCriticalMovementIsImmediateAndFree(t *testing.T) {
	e, _, foe := meleeEncounter(t, 30)
	distance := 20
	e.Space.DistanceFeet = &distance
	action := uuid.New()
	e.OpenChampionCriticalMove(action, foe, false)
	if _, _, err := e.ConsumeChampionCriticalMove(srd521.ChampionCriticalMoveEntry(srd521.TacticalShiftAway, 20)); err == nil || *e.Space.DistanceFeet != 20 || e.CriticalMove == nil {
		t.Fatal("over half Speed movement changed the window or position")
	}
	if feet, direction, err := e.ConsumeChampionCriticalMove(srd521.ChampionCriticalMoveEntry(srd521.TacticalShiftAway, 10)); err != nil || feet != 10 || direction != srd521.TacticalShiftAway || *e.Space.DistanceFeet != 30 || e.Budget.Movement != 30 {
		t.Fatalf("move: %d %q %v %+v", feet, direction, err, e)
	}
	if _, _, err := e.ConsumeChampionCriticalMove(""); err == nil {
		t.Fatal("reused window")
	}
	e.OpenChampionCriticalMove(action, foe, false)
	e.ClearChampionCriticalMove(uuid.New())
	if _, _, err := e.ConsumeChampionCriticalMove(""); err == nil {
		t.Fatal("delayed window")
	}
}

func TestChampionOpportunityCriticalMovementKeepsNPCBudget(t *testing.T) {
	e, _, foe := meleeEncounter(t, 30)
	e.Advance()
	if e.Active().ID != foe {
		t.Fatal("NPC turn")
	}
	action := uuid.New()
	e.OpenChampionCriticalMove(action, foe, true)
	before := e.Budget.Moved
	if feet, direction, err := e.ConsumeChampionCriticalMove(srd521.ChampionCriticalMoveEntry(srd521.TacticalShiftAway, 5)); err != nil || feet != 5 || direction != srd521.TacticalShiftAway || e.Budget.Moved != before {
		t.Fatalf("opportunity move: %d %q %v budget=%+v", feet, direction, err, e.Budget)
	}
}
