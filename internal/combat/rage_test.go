package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestRageEndsAfterAnUnextendedTurn(t *testing.T) {
	e, p, _ := meleeEncounter(t, 30)
	if err := e.Spend(p, EncounterRage); err != nil || e.Budget.BonusAction {
		t.Fatalf("bonus action: %+v %v", e.Budget, err)
	}
	if err := e.Spend(p, EncounterRage); err == nil {
		t.Fatal("a second Bonus Action")
	}
	e.StartRage(&srd521.RageState{ID: "a", StartRound: 1, Round: 1})
	// Round 1 ends with the Rage, and so does the NPC's turn.
	e.Advance()
	e.Advance()
	if e.PlayerRage() == nil || e.Round != 2 {
		t.Fatalf("ended on its first turn: %+v", e)
	}
	// Extended in round 2, it survives that turn's end.
	e.PlayerRage().Round = 2
	e.Advance()
	e.Advance()
	if e.PlayerRage() == nil {
		t.Fatal("ended after an extended turn")
	}
	// Not extended in round 3: it ends with that turn.
	e.Advance()
	if e.PlayerRage() != nil || e.RageEnded != "it was not extended on your turn" {
		t.Fatalf("round 3: %+v %q", e.PlayerRage(), e.RageEnded)
	}
}

func TestRageEndsWhenIncapacitatedOrAfterTenMinutes(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	e.StartRage(&srd521.RageState{ID: "a", StartRound: 1, Round: 1})
	player(e).Incapacitated = true
	e.CheckRage()
	if e.PlayerRage() != nil || e.RageEnded != "you have the Incapacitated condition" {
		t.Fatalf("incapacitated: %q", e.RageEnded)
	}
	e, _, _ = meleeEncounter(t, 30)
	e.Round = 100
	e.StartRage(&srd521.RageState{ID: "a", StartRound: 1, Round: 100})
	e.Advance()
	if e.PlayerRage() != nil || e.RageEnded != "it reached 10 minutes" {
		t.Fatalf("ten minutes: %q", e.RageEnded)
	}
}

// #436: a Rage allows no spellcasting, so the reaction spells refuse while the
// player's Rage is active, whoever's turn it is, and work again after it.
func TestRageRefusesReactionSpells(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	if e.RageCastReason() != "" {
		t.Fatal("no Rage, no reason")
	}
	e.StartRage(&srd521.RageState{ID: "a", StartRound: 1, Round: 1})
	if e.RageCastReason() != srd521.RageNoCastingReason {
		t.Fatal("a Rage gives a reason")
	}
	for name, spend := range map[string]func() error{"Shield": e.SpendShield, "Hellish Rebuke": e.SpendRebuke, "Counterspell": e.SpendCounterspell} {
		if err := spend(); err == nil || err.Error() != srd521.RageNoCastingReason {
			t.Errorf("%s: %v", name, err)
		}
	}
	e.EndRage("test")
	if e.RageCastReason() != "" {
		t.Fatal("the reason outlived the Rage")
	}
}
