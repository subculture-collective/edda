package game

import (
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"github.com/google/uuid"
	"testing"
)

func TestOilDouseOrdinaryAttackOnly(t *testing.T) {
	id := uuid.New()
	enc := &combat.Encounter{Status: "active", Actors: []combat.EncounterActor{{ID: id, Player: true, HP: 10}, {ID: uuid.New(), HP: 8}}}
	for _, tc := range []struct {
		budget combat.TurnBudget
		want   bool
	}{
		{combat.TurnBudget{Action: true}, true}, {combat.TurnBudget{Attacks: 1}, true}, {combat.TurnBudget{SurgeAction: true}, true},
		{combat.TurnBudget{BonusAction: true}, false}, {combat.TurnBudget{HasteAction: true}, false}, {combat.TurnBudget{PactExtra: true, Attacks: 1}, false},
	} {
		enc.Budget = tc.budget
		if got := OilAttackAvailable(enc, id); got != tc.want {
			t.Fatal(tc, got)
		}
	}
	enc.Budget.Action = true
	enc.Turn = 1
	if OilAttackAvailable(enc, id) {
		t.Fatal("other turn allowed")
	}
}
