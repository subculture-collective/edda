package combat

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestMountedTurn(t *testing.T) {
	_, rev, err := srd521.FormRecord(srd521.RidingHorseForm)
	if err != nil {
		t.Fatal(err)
	}
	form, err := srd521.NewFormSnapshot(srd521.RidingHorseForm, rev, "large")
	if err != nil {
		t.Fatal(err)
	}
	rider, horse := uuid.New(), uuid.New()
	encounter := func() *Encounter {
		d, sight := 5, true
		return &Encounter{Status: "active", Round: 1, Budget: TurnBudget{Movement: 25, Action: true, BonusAction: true}, Actors: []EncounterActor{
			{ID: rider, Player: true, Initiative: 18, Size: "medium", Speed: 25, HP: 10},
			{ID: horse, Initiative: 9, Ally: true, HP: 13, Speed: 60, Size: "large", Foe: &FoeFacts{Space: &Space{DistanceFeet: &d, LineOfSight: &sight, Cover: "none"}, Horse: &HorseFacts{Form: form, Willing: true, Anatomy: true}}},
			{ID: uuid.New(), HP: 5},
		}}
	}
	for _, edit := range []func(*Encounter){
		func(e *Encounter) { e.Turn = 2 }, func(e *Encounter) { e.Budget.Movement = 11 },
		func(e *Encounter) { e.Actors[1].Speed = 100 }, func(e *Encounter) { e.Actors[1].Foe.Horse = nil },
		func(e *Encounter) { e.Actors[1].Foe.Horse.Form.Revision = "old" },
		func(e *Encounter) { e.Actors[1].Foe.Horse.Anatomy = false },
		func(e *Encounter) { e.Actors[1].Foe.Space.DistanceFeet = nil },
		func(e *Encounter) { e.Actors[1].Ally = false }, func(e *Encounter) { e.Actors[0].Size = "large" },
		func(e *Encounter) { e.Actors[0].Resized = srd521.EnlargeChoice }, func(e *Encounter) { e.Actors[1].Resized = srd521.ReduceChoice },
	} {
		e := encounter()
		edit(e)
		if e.Spend(rider, EncounterMount) == nil || e.Mount != nil || e.Actors[1].Initiative != 9 {
			t.Fatal("ineligible mount")
		}
	}
	e := encounter()
	if err := e.Spend(rider, EncounterMount); err != nil {
		t.Fatal(err)
	}
	e.Actors[0].Resized = srd521.EnlargeChoice // The ride goes on.
	if e.Budget.Movement != 13 || e.Actors[1].Initiative != 18 || e.Spend(rider, "horse-attack") == nil {
		t.Fatal("control")
	}
	for range 12 {
		if err := e.Spend(rider, "horse-move"); err != nil {
			t.Fatal(err)
		}
	}
	if e.Spend(rider, "horse-move") == nil || e.Mount.Budget.Movement != 0 || !e.Mount.Budget.Action || !e.Budget.Action || !e.Budget.BonusAction {
		t.Fatal("horse allowance")
	}
	public, err := json.Marshal(e.Public())
	if err != nil || strings.Contains(string(public), rev) || strings.Contains(string(public), "mounted_turn") {
		t.Fatal("private facts")
	}
	if e.Spend(rider, "dismount") != nil || e.Budget.Movement != 1 || e.Actors[1].Initiative != 9 {
		t.Fatal("dismount")
	}
	e = encounter()
	e.Budget.Movement = 50
	if e.Spend(rider, EncounterMount) != nil || e.Spend(rider, "horse-dodge") != nil || e.Spend(rider, "dismount") != nil || e.Spend(rider, EncounterMount) != nil || e.Spend(rider, "horse-dash") == nil {
		t.Fatal("remount refreshed action")
	}
}
