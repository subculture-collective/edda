package combat

import (
	"testing"

	"github.com/google/uuid"
)

func TestGatheringIsNoFight(t *testing.T) {
	me := EncounterActor{ID: uuid.New(), Name: "Ash", HP: 9, MaxHP: 10}
	dying := EncounterActor{ID: uuid.New(), Name: "Bram", Ally: true, MaxHP: 10}
	e := Gathering(me, []EncounterActor{dying}, 500)
	if !e.Gathered() || !e.Active().Player || e.Active().ID != me.ID || !e.Budget.Action || !e.Budget.BonusAction {
		t.Fatalf("%+v", e)
	}
	if clock, ok := e.RollClock(); !ok || clock != 500 {
		t.Fatalf("clock %d, %v", clock, ok)
	}
	// Nobody has to stand for it to go on, and the dying can be healed.
	e.SetHP(dying.ID, 0)
	if e.Status != "active" || !e.CanHeal(dying) || e.CanHeal(e.Actors[0]) {
		t.Fatalf("status %s", e.Status)
	}
	fight := &Encounter{Status: "active", Actors: e.Actors}
	if fight.Gathered() || fight.CanHeal(dying) || (*Encounter)(nil).Gathered() {
		t.Fatal("an ally that fell in a fight can be healed")
	}
}
