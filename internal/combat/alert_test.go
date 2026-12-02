package combat

import (
	"testing"

	"github.com/google/uuid"
)

func alertEncounter() *Encounter {
	e := &Encounter{Status: "active", Round: 1, Actors: []EncounterActor{
		{ID: uuid.New(), Name: "Foe", HP: 10, Initiative: 17},
		{ID: uuid.New(), Name: "Player", HP: 10, Player: true, Initiative: 10},
		{ID: uuid.New(), Name: "Hound", HP: 10, Ally: true, Initiative: 3},
	}}
	e.ResetBudget()
	return e
}

// #385: the window opens only before the first turn with a willing ally, and
// neither participant may be Incapacitated.
func TestAlertSwap(t *testing.T) {
	e := alertEncounter()
	e.OpenAlertSwap()
	if !e.AlertSwap {
		t.Fatal("no window")
	}
	hound := e.Actors[2].ID
	if err := e.SwapInitiative(e.Actors[0].ID); err == nil {
		t.Fatal("swapped with a foe")
	}
	if err := e.SwapInitiative(uuid.New()); err == nil {
		t.Fatal("swapped with a stranger")
	}
	e.Actors[1].Incapacitated = true
	if err := e.SwapInitiative(hound); err == nil {
		t.Fatal("an Incapacitated player swapped")
	}
	e.Actors[1].Incapacitated = false
	if err := e.SwapInitiative(hound); err != nil {
		t.Fatal(err)
	}
	if e.AlertSwap || e.Actors[1].ID != hound || e.Actors[1].Initiative != 10 || !e.Actors[2].Player || e.Actors[2].Initiative != 3 {
		t.Fatalf("%+v", e.Actors)
	}
	if err := e.SwapInitiative(uuid.Nil); err == nil {
		t.Fatal("swapped late")
	}

	for name, change := range map[string]func(*Encounter){
		"after the first turn": func(e *Encounter) { e.Turn = 1 },
		"in round 2":           func(e *Encounter) { e.Round = 2 },
		"fallen ally":          func(e *Encounter) { e.Actors[2].HP = 0 },
		"incapacitated ally":   func(e *Encounter) { e.Actors[2].Incapacitated = true },
	} {
		e := alertEncounter()
		change(e)
		if e.OpenAlertSwap(); e.AlertSwap {
			t.Errorf("%s: window opened", name)
		}
	}
}
