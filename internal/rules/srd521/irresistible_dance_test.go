package srd521

import (
	"slices"
	"testing"
)

func TestIrresistibleDanceSourceRiders(t *testing.T) {
	source := SourceID(IrresistibleDanceSpell)
	done := Conditions{Instances: []ConditionInstance{{ID: "dance:one", Condition: ConditionCharmed, Source: source, Creator: "caster"}}}
	otherCharm := Conditions{Instances: []ConditionInstance{{ID: "other:one", Condition: ConditionCharmed, Source: SourceID("charm-person"), Creator: "other"}}}
	attacker := Combatant{ID: "dancer", Conditions: done}
	other := Combatant{ID: "unrelated"}
	f, err := ConditionAttack(attacker, other, true, nil)
	if err != nil || !slices.Contains(f.Disadvantage, "Irresistible Dance") || !slices.Contains(f.SourceIDs, source) {
		t.Fatalf("outgoing %+v %v", f, err)
	}
	f, err = ConditionAttack(other, attacker, true, nil)
	if err != nil || !slices.Contains(f.Advantage, "Irresistible Dance") {
		t.Fatalf("incoming %+v %v", f, err)
	}
	if _, err = ConditionAttack(attacker, Combatant{ID: "caster"}, true, nil); err == nil {
		t.Fatal("attacked charmer")
	}
	if done.SaveDisadvantage("dexterity") != "Irresistible Dance" || done.SaveDisadvantage("wisdom") != "" || otherCharm.SaveDisadvantage("dexterity") != "" {
		t.Fatal("wrong Dexterity save rider")
	}
}
