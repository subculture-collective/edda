package srd521

import (
	"slices"
	"testing"
)

func TestEmpoweredChoiceIndices(t *testing.T) {
	for _, tc := range []struct {
		choice string
		want   []int
		ok     bool
	}{
		{EmpoweredAccept, nil, true}, {"empowered-spell:1,2", []int{0, 1}, true}, {"empowered-spell:3", []int{2}, true}, {"empowered-spell:1,2,3", nil, false}, {"empowered-spell:1,1", nil, false}, {"empowered-spell:2,1", nil, false}, {"empowered-spell:0", nil, false}, {"empowered-spell:4", nil, false}, {"empowered-spell:01", nil, false}, {RollAccept, nil, false}, {SeekingFirst, nil, false},
	} {
		got, ok := EmpoweredChoiceIndices(tc.choice, 3, 2)
		if ok != tc.ok || !slices.Equal(got, tc.want) {
			t.Errorf("%s: got %v %v", tc.choice, got, ok)
		}
	}
}
func TestEmpoweredHitSpecExactTypeAndCriticalDice(t *testing.T) {
	spell, _ := CohortSpellByID(RayOfSicknessSpell)
	a := &AttackReceipt{Kind: SpellCast, Weapon: spell.Label, Outcome: "critical-hit", DamageType: "poison", DamageDice: []int{1, 2, 3, 4, 5, 6}, Damage: 21}
	if sides, ok := EmpoweredHitSpec(spell, 10, 2, a); !ok || sides != 8 {
		t.Fatalf("critical source %d %v", sides, ok)
	}
	for _, mutate := range []func(*AttackReceipt){
		func(a *AttackReceipt) { a.DamageType = "fire" }, func(a *AttackReceipt) { a.Damage++ }, func(a *AttackReceipt) { a.DamageDice = a.DamageDice[:5] }, func(a *AttackReceipt) { a.Outcome = "miss" }, func(a *AttackReceipt) { a.Kind = MartialAttack }, func(a *AttackReceipt) { a.DamageDice = []int{0, 2, 3, 4, 5, 7} },
	} {
		copy := *a
		mutate(&copy)
		if _, ok := EmpoweredHitSpec(spell, 10, 2, &copy); ok {
			t.Fatalf("malformed damage %+v", copy)
		}
	}
}
