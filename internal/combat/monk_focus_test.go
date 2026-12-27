package combat

import "testing"

// Patient Defense and Step of the Wind spend one Bonus Action, free or paid
// (#792, #793), and take only what each names.
func TestFocusBonusActions(t *testing.T) {
	for kind, want := range map[string]struct {
		movement          int
		disengaged, dodge bool
		jump              bool
	}{
		EncounterBonusDisengage:      {30, true, false, false},
		EncounterBonusDisengageDodge: {30, true, true, false},
		EncounterStepDash:            {60, false, false, false},
		EncounterStepDashDisengage:   {60, true, false, true},
	} {
		e, p, _ := meleeEncounter(t, 30)
		if err := e.Spend(p, kind); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		b := e.Budget
		if b.BonusAction || !b.Action || b.Movement != want.movement || b.Disengaged != want.disengaged || e.player().Dodging != want.dodge || b.JumpDoubled != want.jump {
			t.Errorf("%s: budget %+v dodging %v", kind, b, e.player().Dodging)
		}
		if err := e.Spend(p, kind); err == nil {
			t.Errorf("%s took a second Bonus Action", kind)
		}
		// The Dodge lasts until the start of the Monk's next turn.
		if want.dodge {
			e.Advance()
			if !e.player().Dodging {
				t.Error("the Dodge ended with the Monk's turn")
			}
			if e.Advance(); e.player().Dodging {
				t.Error("the Dodge outlived the start of the Monk's next turn")
			}
		}
	}
}

// Fleet Step (#819) lets Step of the Wind follow another Bonus Action at once,
// and only at once.
func TestFleetStepFollowsAnotherBonusAction(t *testing.T) {
	bonus := func() (*Encounter, func(kind string) error) {
		e, p, _ := meleeEncounter(t, 30)
		spend := func(kind string) error {
			before := e.Budget.BonusAction
			if err := e.Spend(p, kind); err != nil {
				return err
			}
			e.OpenFleetStep(before, kind)
			return nil
		}
		if err := spend(EncounterBonusDisengage); err != nil {
			t.Fatal(err)
		}
		if !e.StepFree() {
			t.Fatal("no window after a Bonus Action")
		}
		return e, spend
	}
	e, spend := bonus()
	if err := spend(EncounterStepDash); err != nil || e.Budget.Movement != 60 {
		t.Fatalf("Fleet Step: %v %+v", err, e.Budget)
	}
	// Step of the Wind opens no window for another Step.
	if e.StepFree() || spend(EncounterStepDash) == nil {
		t.Fatal("Fleet Step repeated")
	}
	// Anything in between closes the window.
	e, spend = bonus()
	if err := spend(EncounterDodge); err != nil {
		t.Fatal(err)
	}
	if e.StepFree() || spend(EncounterStepDash) == nil {
		t.Fatal("the window outlived another action")
	}
	// An action with no Bonus Action opens none.
	e, p, _ := meleeEncounter(t, 30)
	if err := e.Spend(p, EncounterDodge); err != nil {
		t.Fatal(err)
	}
	if e.OpenFleetStep(true, EncounterDodge); e.StepFree() {
		t.Fatal("an action opened the window")
	}
}
