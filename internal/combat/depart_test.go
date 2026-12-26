package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// A player whom magic takes away is free of whoever held them, and the fight is
// over without anyone defeated.
func TestDepartEndsTheFightAndTheHold(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	addInstance(t, e.actor(p), grapple(n, "held", srd521.GrappleHandMain))
	e.Depart()
	if e.Status != "completed" || !e.Departed || e.Defeated() || len(e.actor(p).Instances) != 0 {
		t.Fatalf("status %s, departed %v, held by %+v", e.Status, e.Departed, e.actor(p).Instances)
	}
	if foes, err := e.DefeatedExperience(); err != nil || len(foes) != 0 {
		t.Fatal("leaving a fight gave Experience")
	}
}

func TestSpendPassage(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if err := e.SpendPassage(n, 5, false); err == nil {
		t.Fatal("the passage is the active player's")
	}
	if err := e.SpendPassage(p, 5, false); err != nil || e.Budget.Movement != 25 {
		t.Fatalf("a step costs 5 feet: %v, %d left", err, e.Budget.Movement)
	}
	if err := e.SpendPassage(p, 10, true); err != nil || e.Budget.Movement != 15 || e.Budget.Moved != 0 {
		t.Fatalf("a stride costs 10 feet: %v, %d left", err, e.Budget.Movement)
	}
	if err := e.SpendPassage(p, 10, true); err == nil || e.Budget.Movement != 15 {
		t.Fatalf("a second stride in one turn: %d left", e.Budget.Movement)
	}
	e.Advance()
	e.Advance()
	if err := e.SpendPassage(p, 10, true); err != nil {
		t.Fatalf("a stride on the next turn: %v", err)
	}
	e.Budget.Movement = 5
	e.Budget.StrideUsed = false
	if err := e.SpendPassage(p, 10, true); err == nil || e.Budget.StrideUsed {
		t.Fatal("a stride without the movement for it")
	}
	addInstance(t, e.actor(p), srd521.ConditionInstance{ID: "s", Condition: srd521.ConditionStunned})
	if err := e.SpendPassage(p, 5, false); err == nil {
		t.Fatal("a Stunned player stepped through")
	}
}

// A fight can end when a charm or a suggestion of the player's holds everyone
// left standing, and whoever fell before that still counts.
func TestStandDown(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if e.AtPeace() {
		t.Fatal("the foe still fights")
	}
	charm := srd521.ConditionInstance{ID: "charm-person:cast-1", Condition: srd521.ConditionCharmed, Source: srd521.CharmPersonSource, Creator: p.String()}
	afflict(t, e, p, n, charm, Affliction{CastID: "cast-1", Spell: srd521.CharmPersonSpell, DamageEnds: true}, 600)
	e.Afflictions[0].FoeCast = true
	if e.AtPeace() {
		t.Fatal("a foe's charm ends no fight")
	}
	e.Afflictions[0].FoeCast, e.Afflictions[0].Spell = false, srd521.ModifyMemorySpell
	if e.AtPeace() {
		t.Fatal("Modify Memory ends no fight")
	}
	e.Afflictions[0].Spell, e.Afflictions[0].Choice = srd521.ImprisonmentSpell, srd521.PrisonChains
	if e.AtPeace() {
		t.Fatal("a chained foe can still fight")
	}
	e.Afflictions[0].Spell, e.Afflictions[0].Choice = srd521.CharmPersonSpell, ""
	if err := e.Spend(p, EncounterStandDown); err != nil || !e.AtPeace() || !e.Budget.Action {
		t.Fatalf("at peace %t, %+v, %v", e.AtPeace(), e.Budget, err)
	}
	e.StandDown()
	if e.Status != "completed" || e.AtPeace() || e.Defeated() {
		t.Fatalf("after it: %+v", e)
	}
	if foes, err := e.DefeatedExperience(); err != nil || len(foes) != 0 {
		t.Fatalf("a charmed foe was defeated: %+v %v", foes, err)
	}
}
