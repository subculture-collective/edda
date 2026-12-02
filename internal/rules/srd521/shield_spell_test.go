package srd521

import (
	"slices"
	"testing"
)

func TestApplyShieldTurnsAHitIntoAMiss(t *testing.T) {
	// The foe's total of 18 hit Armor Class 15; Shield makes it 20.
	attack := &AttackReceipt{Outcome: "hit", Die: 16, Total: 18, Damage: 7, DamageType: "slashing"}
	r := ApplyShield(attack, 15)
	if attack.Outcome != "miss" || attack.Damage != 0 || attack.Shield != r || r.ArmorClassBefore != 15 || r.ArmorClassAfter != 20 || r.OutcomeBefore != "hit" || r.OutcomeAfter != "miss" || !slices.Contains(attack.SourceIDs, ShieldSource) {
		t.Fatalf("%+v %+v", attack, r)
	}
	if r.Note() != " Shield: Armor Class 15 to 20. The attack misses." {
		t.Fatalf("note %q", r.Note())
	}
}

func TestApplyShieldLeavesHitsItCannotStop(t *testing.T) {
	cases := map[string]AttackReceipt{
		"total meets the new Armor Class": {Outcome: "hit", Die: 18, Total: 20, Damage: 5},
		"natural 20":                      {Outcome: "critical-hit", Die: 20, Total: 21, Damage: 10},
	}
	for name, attack := range cases {
		a := attack
		r := ApplyShield(&a, 15)
		if a.Outcome != attack.Outcome || a.Damage != attack.Damage || r.OutcomeBefore != r.OutcomeAfter {
			t.Errorf("%s: %+v", name, a)
		}
	}
	// A miss stays a miss.
	miss := &AttackReceipt{Outcome: "miss", Die: 4, Total: 6}
	if r := ApplyShield(miss, 15); miss.Outcome != "miss" || r.Note() != " Shield: Armor Class 15 to 20." {
		t.Fatalf("%+v %q", miss, r.Note())
	}
	var none *ShieldReceipt
	if none.Note() != "" {
		t.Fatal("nil note")
	}
}

func TestShieldIsAReactionCohortSpell(t *testing.T) {
	s, ok := CohortSpellByID(ShieldSpell)
	if !ok || s.Level != 1 || s.Casting != CastingReaction || !s.Somatic || s.NoVerbal || s.Concentration != 0 {
		t.Fatalf("%+v", s)
	}
}
