package combat

import (
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestSavageWindowHoldsEveryOtherActionUntilClosed(t *testing.T) {
	e, p, n := meleeEncounter(t, 5)
	attack := &srd521.AttackReceipt{Outcome: "hit", SavageAttacker: &srd521.SavageAttackerReceipt{Rolls: []srd521.WeaponDamageRoll{{Dice: []int{2}}, {Dice: []int{5}}}}}
	if e.Active().ID != p || e.SavageWindowOpen() != nil || e.Spend(p, EncounterDamageChoice) == nil {
		t.Fatal("a window before a hit")
	}
	// Only the player's own turn opens one, and a receipt without two rolls is not a window.
	if e.OpenSavage(SavageWindow{TargetID: n, Attack: &srd521.AttackReceipt{}}) || e.Budget.SavageUsed {
		t.Fatal("opened without rolls")
	}
	if !e.OpenSavage(SavageWindow{TargetID: n, Entry: "x", Weapon: "greatsword", Attack: attack}) || !e.Budget.SavageUsed {
		t.Fatal("did not open")
	}
	for _, kind := range []string{EncounterEndTurn, srd521.MartialAttack, EncounterDodge, EncounterMove} {
		if err := e.Spend(p, kind); err == nil || err.Error() != SavageWaitingReason {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	// The window survives the encounter's save and reload.
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var back Encounter
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if w := back.SavageWindowOpen(); w == nil || w.TargetID != n || w.Attack.SavageAttacker.Rolls[1].Dice[0] != 5 {
		t.Fatalf("reloaded: %+v", w)
	}
	// Choosing costs nothing from the turn.
	budget := e.Budget
	if err := e.Spend(p, EncounterDamageChoice); err != nil || e.Budget != budget {
		t.Fatalf("choice: %v %+v", err, e.Budget)
	}
	e.CloseSavage()
	if e.SavageWindowOpen() != nil || e.Spend(p, EncounterDamageChoice) == nil || e.Spend(p, EncounterEndTurn) != nil {
		t.Fatal("closed window")
	}
}
