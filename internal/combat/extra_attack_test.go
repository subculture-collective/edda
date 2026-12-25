package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Extra Attack gives two attacks for one Attack action on the actor's own turn
// only, and a Prone NPC stands as its turn starts.
func TestExtraAttackAndNPCStanding(t *testing.T) {
	player, foe := uuid.New(), uuid.New()
	e := &Encounter{Status: "active", Round: 1, Actors: []EncounterActor{{ID: player, Player: true, HP: 10, AttacksPerAction: 2}, {ID: foe, Name: "Foe", HP: 10, Conditions: srd521.Conditions{Prone: true}}}, Budget: TurnBudget{Action: true, Movement: 30}}
	if e.Spend(foe, EncounterUnarmed) == nil {
		t.Fatal("attacked off turn")
	}
	for _, kind := range []string{EncounterUnarmed, srd521.MartialAttack} {
		if err := e.Spend(player, kind); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	if e.Spend(player, EncounterUnarmed) == nil {
		t.Fatal("made a third attack")
	}
	// Action Surge's extra Action is another Attack action, again two attacks.
	e.Budget.SurgeAction = true
	if e.Spend(player, EncounterUnarmed) != nil || e.Budget.Attacks != 1 {
		t.Fatalf("surge: %+v", e.Budget)
	}
	e.Advance()
	if e.Budget.Attacks != 0 || e.Actors[1].Prone || e.Budget.Movement != 15 || !slices.Equal(e.NPCStood(), []string{"Foe"}) {
		t.Fatalf("NPC turn: %+v %+v stood=%q", e.Budget, e.Actors[1], e.NPCStood())
	}
	// A creature whose Speed is 0 stays Prone.
	e.Advance()
	held := srd521.ConditionInstance{ID: "g", Condition: srd521.ConditionRestrained, Source: "srd-5.2.1:test"}
	e.Actors[1].Prone, e.Actors[1].Instances = true, []srd521.ConditionInstance{held}
	e.Advance()
	if !e.Actors[1].Prone {
		t.Fatal("stood with Speed 0")
	}
}
