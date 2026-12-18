package combat

import (
	"testing"

	"github.com/google/uuid"
)

func TestAcrobaticMovementCrossesTenFeetAtOrdinaryCost(t *testing.T) {
	actor, foe := uuid.New(), uuid.New()
	e, err := NewEncounter(EncounterActor{ID: actor, HP: 12}, EncounterActor{ID: foe, HP: 12}, 0, fixedEncounterDice(9))
	if err != nil {
		t.Fatal(err)
	}
	e.SetAcrobaticMovement(false)
	if cost := e.MoveCost(); cost != 10 {
		t.Fatalf("ordinary acrobatic transit cost = %d", cost)
	}
	if err := e.Spend(actor, EncounterMove); err != nil || e.Budget.Movement != 20 || e.Budget.Moved != 10 {
		t.Fatalf("acrobatic transit: movement=%d moved=%d err=%v", e.Budget.Movement, e.Budget.Moved, err)
	}
}

func TestAcrobaticMovementKeepsDifficultTerrainCost(t *testing.T) {
	actor, foe := uuid.New(), uuid.New()
	e, err := NewEncounter(EncounterActor{ID: actor, HP: 12}, EncounterActor{ID: foe, HP: 12}, 0, fixedEncounterDice(9))
	if err != nil {
		t.Fatal(err)
	}
	e.Hail = &SpellHail{CasterID: foe, Members: []uuid.UUID{actor}, Round: e.Round, Turn: e.Turn}
	e.SetAcrobaticMovement(true)
	if cost := e.MoveCost(); cost != 30 {
		t.Fatalf("difficult acrobatic transit cost = %d", cost)
	}
	if err := e.Spend(actor, EncounterMove); err != nil || e.Budget.Movement != 0 || e.Budget.Moved != 10 {
		t.Fatalf("acrobatic difficult transit: movement=%d moved=%d err=%v", e.Budget.Movement, e.Budget.Moved, err)
	}
}
