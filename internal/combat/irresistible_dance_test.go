package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"testing"
)

func TestIrresistibleDanceFailureExpiresOnlyItsOwnCharm(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	source := srd521.IrresistibleDanceSource
	dance := srd521.ConditionInstance{ID: "dance:one", Source: source, Condition: srd521.ConditionCharmed, Creator: p.String()}
	other := srd521.ConditionInstance{ID: "other:one", Source: srd521.AnimalFriendshipSource, Condition: srd521.ConditionCharmed, Creator: p.String()}
	for _, inst := range []srd521.ConditionInstance{dance, other} {
		c, err := e.actor(n).WithInstance(inst)
		if err != nil {
			t.Fatal(err)
		}
		e.actor(n).Conditions = c
	}
	e.AddTurnEffect(TurnEffect{ID: "cast-one", Spell: srd521.IrresistibleDanceSpell, Kind: TurnEffectDanceFailure, CasterID: p, TargetID: n, Choice: dance.ID, Concentration: true}, srd521.EncounterRoundsPerMinute)
	if !e.Dancing(n) || actorSpeed(*e.actor(n)) != 0 {
		t.Fatal("no movement rider")
	}
	e.Advance()
	if e.Budget.Movement != 0 {
		t.Fatalf("movement %d", e.Budget.Movement)
	}
	for i := 0; i < 20; i++ {
		e.Advance()
		e.ExpireTurnEffects()
	}
	if e.Dancing(n) || e.actor(n).HasFromSource(srd521.ConditionCharmed, source) || !e.actor(n).HasFromSource(srd521.ConditionCharmed, other.Source) {
		t.Fatal("wrong charm expiry")
	}
}
