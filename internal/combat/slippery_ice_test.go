package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"testing"
)

func TestIceStepNonstackingAndUnsupportedDisplacement(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	loc := uuid.New()
	e.Hail = &SpellHail{CasterID: n, Members: []uuid.UUID{p}, Round: e.Round, Turn: e.Turn}
	e.Zone = &SpellZone{Spell: srd521.SleetStormSpell, Members: []uuid.UUID{p}}
	if err := e.IceStep(p, loc, "enter", EncounterMove); err != nil {
		t.Fatal(err)
	}
	if due, err := e.CompleteIceStep(p, loc); err == nil || due {
		t.Fatal("unspent step settled")
	}
	if e.MoveCost() != 10 || e.Spend(p, EncounterMove) != nil || e.Budget.Movement != 20 {
		t.Fatal("overlapping actual Difficult Terrain stacked")
	}
	due, err := e.CompleteIceStep(p, loc)
	if err != nil || !due {
		t.Fatal("first entry", due, err)
	}
	if e.Spend(p, EncounterMove) == nil || e.Teleport(10) == nil || e.FreeMove(EncounterRetreat, 5, "feature") == nil {
		t.Fatal("unruled displacement admitted")
	}
	if e.IceStep(p, uuid.New(), "leave", EncounterMove) == nil {
		t.Fatal("foreign location")
	}
	if e.IceStep(p, loc, "leave", EncounterMove) != nil {
		t.Fatal("explicit leave")
	}
	e.Active().FreeMovement = true
	if e.MoveCost() != 5 {
		t.Fatal("Freedom of Movement must ignore difficult terrain")
	}
	if e.Spend(p, EncounterMove) != nil {
		t.Fatal("ruled leave")
	}
	due, err = e.CompleteIceStep(p, loc)
	if err != nil || due || e.Ice.Occupied {
		t.Fatal("leave incorrectly triggered")
	}
	if e.IceStep(p, loc, "enter", EncounterMove) != nil || !e.IceDifficult(p) || e.MoveCost() != 5 || e.Spend(p, EncounterMove) != nil {
		t.Fatal("known re-entry")
	}
	due, err = e.CompleteIceStep(p, loc)
	if err != nil || due {
		t.Fatal("same-turn duplicate entry")
	}
	e.Advance()
	if e.IceStart() {
		t.Fatal("foe start triggered")
	}
	e.Advance()
	if !e.IceStart() || e.IceStart() {
		t.Fatal("own turn start dedup")
	}
}
