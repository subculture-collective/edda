package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestSteadyAimGivesTheNextAttackRollAdvantageThisTurn(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	if err := e.Spend(p, EncounterSteadyAim); err != nil || e.Budget.BonusAction || e.Budget.Movement != 0 || !e.Budget.SteadyAim {
		t.Fatalf("budget=%+v err=%v", e.Budget, err)
	}
	// Speed 0 for the rest of the turn: no step, and Dash adds nothing.
	if err := e.Spend(p, EncounterMove); err == nil {
		t.Fatal("moved after Steady Aim")
	}
	if err := e.Spend(p, EncounterDash); err != nil || e.Budget.Movement != 0 {
		t.Fatalf("Dash after Steady Aim: %+v %v", e.Budget, err)
	}
	attack, sources, err := e.PlayerAttack()
	if err != nil || !slices.Contains(attack.Advantage, srd521.SteadyAimAdvantage) || !slices.Contains(sources, srd521.SteadyAimSource) {
		t.Fatalf("%+v %v %v", attack, sources, err)
	}
	// Only the next attack roll.
	if err := e.PlayerAttackRoll(true, false); err != nil {
		t.Fatal(err)
	}
	if attack, _, _ := e.PlayerAttack(); slices.Contains(attack.Advantage, srd521.SteadyAimAdvantage) {
		t.Fatal("a second attack kept Steady Aim")
	}
	// Nothing carries into the next turn.
	e2, p2, _ := meleeEncounter(t, 30)
	if err := e2.Spend(p2, EncounterSteadyAim); err != nil {
		t.Fatal(err)
	}
	e2.Advance()
	e2.Advance()
	if e2.Budget.SteadyAim || e2.Budget.SpeedZero || e2.Budget.Movement != 30 {
		t.Fatalf("carried over: %+v", e2.Budget)
	}
}

func TestSteadyAimNeedsNoMovementAndTheBonusAction(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	if err := e.Spend(p, EncounterMove); err != nil {
		t.Fatal(err)
	}
	if err := e.Spend(p, EncounterSteadyAim); err == nil {
		t.Fatal("Steady Aim after moving 5 feet")
	}
	e, p, _ = meleeEncounter(t, 30)
	e.Budget.BonusAction = false
	if err := e.Spend(p, EncounterSteadyAim); err == nil {
		t.Fatal("Steady Aim without the Bonus Action")
	}
}

func TestSneakAttackUseEndsWithTheTurn(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	e.Budget.SneakAttackUsed = true
	e.Advance()
	if e.Budget.SneakAttackUsed {
		t.Fatal("Sneak Attack use carried into the next turn")
	}
}

func TestElusiveRemovesAdvantageAgainstTheRogue(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	player(e).Reckless = true
	player(e).Elusive = true
	e.Advance()
	if incoming, err := e.IncomingAttack(); err != nil || len(incoming.Advantage) != 0 {
		t.Fatalf("Elusive: %+v %v", incoming, err)
	}
	// Incapacitated: the ordinary calculation applies.
	player(e).Conditions = srd521.Conditions{Incapacitated: true}
	if incoming, err := e.IncomingAttack(); err != nil || !slices.Contains(incoming.Advantage, srd521.RecklessTarget) {
		t.Fatalf("Incapacitated: %+v %v", incoming, err)
	}
}

// Jump's distance counts as movement for Steady Aim even though the spell
// always spends ten feet. Neither a second use nor a rejected use may move.
func TestJumpMovementAndSteadyAim(t *testing.T) {
	e, actor, _ := meleeEncounter(t, 30)
	before := e.Budget
	if e.Spend(actor, EncounterJump) == nil || e.Budget != before {
		t.Fatal("spent movement without a prepared jump")
	}
	e.PrepareJump(20)
	if err := e.Spend(actor, EncounterJump); err != nil || e.Budget.Moved != 20 || e.Budget.Movement != 20 || !e.Budget.JumpUsed {
		t.Fatalf("jump: %+v, %v", e.Budget, err)
	}
	before = e.Budget
	e.PrepareJump(1)
	if e.Spend(actor, EncounterJump) == nil || e.Spend(actor, EncounterSteadyAim) == nil || e.Budget != before {
		t.Fatal("second jump or Steady Aim after moving")
	}
	e.Advance()
	e.Advance()
	if e.Budget.JumpUsed || e.Budget.Moved != 0 || e.Spend(actor, EncounterSteadyAim) != nil {
		t.Fatal("movement carried into the next turn")
	}
	e.PrepareJump(20)
	if e.Spend(actor, EncounterJump) == nil || e.Budget.JumpUsed {
		t.Fatal("free jump with zero movement")
	}
}
