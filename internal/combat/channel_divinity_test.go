package combat

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// Turn Undead gives two conditions, each with its own record, so damage ends
// both of this effect's instances and leaves every other source of either.
func TestTurnUndeadDamageEndsOnlyItsOwnFrightenedAndIncapacitated(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	fear := srd521.ConditionInstance{ID: "turn-undead:a:frightened", Condition: srd521.ConditionFrightened, Source: srd521.TurnUndeadConditionSource, Creator: p.String()}
	daze := srd521.ConditionInstance{ID: "turn-undead:a:incapacitated", Condition: srd521.ConditionIncapacitated, Source: srd521.TurnUndeadConditionSource}
	elsewhere := srd521.ConditionInstance{ID: "other-fear", Condition: srd521.ConditionFrightened, Source: "srd-5.2.1:content/spells/fear", Creator: p.String()}
	addInstance(t, npcActor(e), elsewhere)
	afflict(t, e, p, n, fear, Affliction{CastID: "a:frightened", Spell: srd521.TurnUndeadSpell, DamageEnds: true}, srd521.ChannelFearRounds)
	afflict(t, e, p, n, daze, Affliction{CastID: "a:incapacitated", Spell: srd521.TurnUndeadSpell, DamageEnds: true}, srd521.ChannelFearRounds)
	if len(e.Afflictions) != 2 || !npcActor(e).HasFromSource(srd521.ConditionIncapacitated, srd521.TurnUndeadConditionSource) {
		t.Fatalf("afflictions %+v conditions %+v", e.Afflictions, npcActor(e).Instances)
	}
	// Damage to another creature changes nothing; damage to the target ends both.
	if len(e.EndOnDamage(p)) != 0 || len(e.Afflictions) != 2 {
		t.Fatal("damage to the player ended the effect")
	}
	if ended := e.EndOnDamage(n); len(ended) != 2 || len(e.Afflictions) != 0 {
		t.Fatalf("ended %+v left %+v", ended, e.Afflictions)
	}
	left := npcActor(e).Instances
	if len(left) != 1 || left[0].ID != "other-fear" || npcActor(e).HasFromSource(srd521.ConditionFrightened, srd521.TurnUndeadConditionSource) {
		t.Fatalf("left %+v", left)
	}
}

func TestFactsOfNamesTheFocusAndTheKeptFacts(t *testing.T) {
	e, p, n := meleeEncounter(t, 30)
	if _, ok := e.FactsOf(p); ok {
		t.Error("the player has foe facts")
	}
	if facts, ok := e.FactsOf(n); !ok || facts.Space == nil {
		t.Errorf("focus facts: %+v %v", facts, ok)
	}
}
