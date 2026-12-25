package srd521

import (
	"strings"
	"testing"
)

func TestPhantasmalForce(t *testing.T) {
	spell, ok := CohortSpellByID(PhantasmalForceSpell)
	if !ok || spell.Level != 2 || spell.RangeFeet != 60 || spell.Concentration != 60 || spell.Casting != CastingAction || !spell.Somatic || spell.MaterialText != "a bit of fleece" || spell.Costly || spell.ChoiceRequired() {
		t.Fatalf("%+v", spell)
	}
	a, ok := AfflictionByID(PhantasmalForceSpell)
	if !ok || a.Ability != "intelligence" || a.Seconds != 60 || !a.Concentration || a.Repeat || a.DamageEnds || a.DamageSave {
		t.Fatalf("%+v", a)
	}
	if _, gives := AfflictionInstance(PhantasmalForceSpell, "", "cast", "caster"); gives {
		t.Fatal("it gives no condition")
	}
	if !IsHeldSpell(PhantasmalForceSpell) || !HeldAsks(PhantasmalForceSpell, "") || !HeldAsks(PhantasmalForceSpell, CohortMastery) {
		t.Fatal("each casting asks what the creature perceives")
	}
	held, _ := LastingSpellByID(PhantasmalForceSpell)
	for harm, want := range map[string][2]string{
		"":             {"the spell ends.", "up to 1 minute"},
		PhantasmStands: {"more than 5 feet away from it.", "until it gets away from it"},
		PhantasmHunts:  {"can't get away from it.", "on each of your turns"},
	} {
		if got := held.EffectFor(harm, 2); !strings.HasSuffix(got, want[0]) || strings.Contains(got, "2d8") != PhantasmHurts(harm) {
			t.Errorf("%q: %s", harm, got)
		}
		if got := AfflictionLine(PhantasmalForceSpell, harm); !strings.Contains(got, want[1]) || strings.Contains(got, "2d8") != PhantasmHurts(harm) {
			t.Errorf("%q: %s", harm, got)
		}
	}
	if rolls, total, err := RollPhantasm(&faceDice{faces: []int{5, 5}}); err != nil || len(rolls) != 2 || total != 10 {
		t.Fatalf("%v %d %v", rolls, total, err)
	}
}
