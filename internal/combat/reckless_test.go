package combat

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestRecklessAttackLastsUntilThePlayersNextTurn(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	if err := e.PlayerAttackRoll(true, true); err != nil || !player(e).Reckless || !e.Budget.AttackRolled {
		t.Fatalf("declare: %v", err)
	}
	// Only an attack roll using Strength gains from it; the facts every attack
	// shares, a spell's too, don't have it.
	attack, sources, err := e.PlayerAttack()
	if err != nil || slices.Contains(attack.Advantage, srd521.RecklessAdvantage) {
		t.Fatalf("shared facts: %+v %v", attack, err)
	}
	e.RecklessAdvantage(&attack, &sources, "dexterity")
	if slices.Contains(attack.Advantage, srd521.RecklessAdvantage) || slices.Contains(sources, srd521.RecklessSource) {
		t.Fatalf("a Dexterity attack: %+v", attack)
	}
	e.RecklessAdvantage(&attack, &sources, "strength")
	if !slices.Contains(attack.Advantage, srd521.RecklessAdvantage) || !slices.Contains(sources, srd521.RecklessSource) {
		t.Fatalf("a Strength attack: %+v", attack)
	}
	e.Advance()
	incoming, err := e.IncomingAttack()
	if err != nil || !slices.Contains(incoming.Advantage, srd521.RecklessTarget) {
		t.Fatalf("incoming: %+v %v", incoming, err)
	}
	// The player's next turn starts: it ends.
	e.Advance()
	if player(e).Reckless || e.Budget.AttackRolled {
		t.Fatal("lasted into the next turn")
	}
}

func TestRecklessAttackOnlyWithTheFirstAttackRoll(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	// A Grapple or Shove forces a save; it is not an attack roll.
	if err := e.PlayerAttackRoll(false, false); err != nil || e.Budget.AttackRolled {
		t.Fatal("a save counted as an attack roll")
	}
	if err := e.PlayerAttackRoll(false, true); err == nil {
		t.Fatal("reckless without an attack roll")
	}
	if err := e.PlayerAttackRoll(true, false); err != nil {
		t.Fatal(err)
	}
	if err := e.PlayerAttackRoll(true, true); err == nil || player(e).Reckless {
		t.Fatal("a late declaration")
	}
	e.Advance()
	if err := e.PlayerAttackRoll(true, true); err == nil {
		t.Fatal("reckless on another creature's turn")
	}
}

func TestAnAttackRollExtendsRage(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	e.StartRage(&srd521.RageState{ID: "a", StartRound: 1, Round: 1})
	e.Advance()
	e.Advance()
	// Round 2: attacking extends it like the Bonus Action.
	if err := e.PlayerAttackRoll(false, false); err != nil || e.PlayerRage().Round != 2 {
		t.Fatalf("extend: %+v %v", e.PlayerRage(), err)
	}
	e.Advance()
	e.Advance()
	if e.PlayerRage() == nil {
		t.Fatal("ended after an attacking turn")
	}
}

func TestPounceMovesHalfSpeedWithoutMovement(t *testing.T) {
	e, _, _ := meleeEncounter(t, 30)
	distance := 30
	e.Space.DistanceFeet = &distance
	if err := e.Pounce(20); err == nil || *e.Space.DistanceFeet != 30 {
		t.Fatal("pounced past half Speed")
	}
	if err := e.Pounce(15); err != nil || *e.Space.DistanceFeet != 15 || e.Budget.Movement != 30 {
		t.Fatalf("pounce: %v %d %+v", err, *e.Space.DistanceFeet, e.Budget)
	}
	// It stops at 5 feet.
	if err := e.Pounce(15); err == nil {
		t.Fatal("pounced through the foe")
	}
	player(e).Prone = true
	distance = 30
	e.Space.DistanceFeet = &distance
	// Crawling costs double: 15 feet of Speed moves 5 feet.
	if err := e.Pounce(10); err == nil {
		t.Fatal("crawled 10 feet")
	}
}
