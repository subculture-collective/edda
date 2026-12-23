package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A Breath Weapon takes the place of one attack of an Attack action, once per
// action, in either order with the other attack.
func TestBreathWeaponReplacesOneAttack(t *testing.T) {
	player, foe := uuid.New(), uuid.New()
	fresh := func(attacks int) *Encounter {
		return &Encounter{Status: "active", Round: 1, Actors: []EncounterActor{{ID: player, Player: true, HP: 10, AttacksPerAction: attacks}, {ID: foe, HP: 10}}, Budget: TurnBudget{Action: true, BonusAction: true, Movement: 30}}
	}
	e := fresh(1)
	if e.Spend(foe, EncounterBreathWeapon) == nil {
		t.Fatal("exhaled on another turn")
	}
	if e.Spend(player, EncounterBreathWeapon) != nil || e.Budget.Action || e.Spend(player, EncounterUnarmed) == nil {
		t.Fatalf("one attack: %+v", e.Budget)
	}
	for _, order := range [][]string{{EncounterBreathWeapon, srd521.MartialAttack}, {srd521.MartialAttack, EncounterBreathWeapon}} {
		e := fresh(2)
		for _, kind := range order {
			if err := e.Spend(player, kind); err != nil {
				t.Fatalf("%v: %v", order, err)
			}
		}
	}
	e = fresh(3)
	if e.Spend(player, EncounterBreathWeapon) != nil || e.Spend(player, EncounterBreathWeapon) == nil || e.Budget.Attacks != 2 {
		t.Fatalf("second breath in one Attack action: %+v", e.Budget)
	}
	// Action Surge's extra action is another Attack action.
	e.Budget.Attacks, e.Budget.SurgeAction = 0, true
	if err := e.Spend(player, EncounterBreathWeapon); err != nil {
		t.Fatal(err)
	}
	e = fresh(2)
	if e.Spend(player, EncounterDash) != nil || e.Spend(player, EncounterBreathWeapon) == nil {
		t.Fatal("exhaled without the Attack action")
	}
}
