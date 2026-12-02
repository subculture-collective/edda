package combat

import (
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// The Boon of Combat Prowess use returns only when the player's own turn
// starts: a foe's turn, or a round that ends without it, gives it back to no
// one.
func TestPeerlessSpentReturnsAtThePlayersOwnTurnStart(t *testing.T) {
	e, p, _ := meleeEncounter(t, 5)
	if e.Active().ID != p {
		t.Fatal("the player acts first")
	}
	e.PeerlessSpent = true
	data, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	var back Encounter
	if err := json.Unmarshal(data, &back); err != nil || !back.PeerlessSpent {
		t.Fatalf("not saved: %v %+v", err, back.PeerlessSpent)
	}
	// The foe's turn starts: still spent.
	e.Advance()
	if e.Active().Player || !e.PeerlessSpent {
		t.Fatalf("a foe's turn: active player %v spent %v", e.Active().Player, e.PeerlessSpent)
	}
	// The player's next turn starts: refreshed, in the next round.
	e.Advance()
	if !e.Active().Player || e.PeerlessSpent || e.Round != 2 {
		t.Fatalf("own turn: active player %v spent %v round %d", e.Active().Player, e.PeerlessSpent, e.Round)
	}
}

// Merge with Shadows ends after a later action, Bonus Action or Reaction, not
// after the activation, a move or the end of the turn.
func TestMergeWithShadowsEndsAfterTheNextActionBonusActionOrReaction(t *testing.T) {
	for _, kind := range []string{srd521.MartialAttack, EncounterDodge, EncounterBonusDash, EncounterRage} {
		e, p, _ := meleeEncounter(t, 5)
		if e.Active().ID != p || !e.MergeWithShadows() || e.MergeWithShadows() {
			t.Fatalf("%s: merge", kind)
		}
		if err := e.Spend(p, EncounterNightSpirit); err != nil || !e.MergedWithShadows() {
			t.Fatalf("the activation ended it: %v", err)
		}
		if err := e.Spend(p, EncounterMove); err != nil || !e.MergedWithShadows() {
			t.Fatalf("moving ended it: %v", err)
		}
		if err := e.Spend(p, kind); err != nil {
			t.Logf("%s: %v", kind, err)
			continue
		}
		if e.MergedWithShadows() {
			t.Fatalf("%s left it in place", kind)
		}
	}
}

// Blink Steps follow only the Attack or Magic action just taken: a move, a
// Bonus Action or any later spend closes the window.
func TestBlinkStepsWindowOpensOnlyAfterAnAttackOrMagicAction(t *testing.T) {
	for kind, opens := range map[string]bool{srd521.MartialAttack: true, srd521.SpellCast: true, EncounterDodge: false, srd521.ConsumableUse: false, EncounterEndTurn: false} {
		e, p, _ := meleeEncounter(t, 5)
		if e.Spend(p, EncounterBlinkSteps) == nil {
			t.Fatalf("%s: the window was open before any action", kind)
		}
		if err := e.Spend(p, kind); err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if e.Budget.BlinkWindow != opens {
			t.Fatalf("%s: window %v, want %v", kind, e.Budget.BlinkWindow, opens)
		}
		if opens {
			if err := e.Spend(p, EncounterBlinkSteps); err != nil || e.Budget.BlinkWindow || e.Budget.Action != (kind == srd521.ConsumableUse) {
				t.Fatalf("%s: blink %v window %v", kind, err, e.Budget.BlinkWindow)
			}
			// One teleport for the action.
			if e.Spend(p, EncounterBlinkSteps) == nil {
				t.Fatal("a second teleport")
			}
		}
	}
}
