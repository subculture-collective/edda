package engine

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// #1550: the Reaction halves the damage of the hit that waited, each part of it once, and
// the familiar's stat block still counts afterwards.
func TestWardResistanceHalvesOneHit(t *testing.T) {
	for name, tc := range map[string]struct {
		familiar, kind string
		amount, want   int
		extra          int
	}{
		"Fire on a Bat":                 {"chain-bat@fly", "fire", 9, 4, 0},
		"a second part":                 {"chain-bat@fly", "piercing", 7, 3, 9},
		"Cold, which the Imp resists":   {"chain-imp@fly", "cold", 9, 9, 0},
		"Bludgeoning on the same Imp":   {"chain-imp@fly", "bludgeoning", 9, 4, 0},
		"a familiar that has no damage": {"chain-bat@fly", "fire", 0, 0, 0},
	} {
		t.Run(name, func(t *testing.T) {
			bond, _, err := srd521.NewFamiliar(tc.familiar, "caster", "cast")
			if err != nil {
				t.Fatal(err)
			}
			hit := &srd521.AttackReceipt{Damage: tc.amount, DamageType: tc.kind}
			if tc.extra > 0 {
				hit.FoeExtra = []srd521.FoeDamage{{DamageType: "fire", Damage: tc.extra}}
			}
			wardResistance(&bond, hit)
			if hit.Damage != tc.want || tc.extra > 0 && hit.FoeExtra[0].Damage != tc.extra/2 {
				t.Fatalf("damage %d, %+v; want %d", hit.Damage, hit.FoeExtra, tc.want)
			}
			// The ward is for that hit alone: nothing about the familiar changed.
			if again, _, _ := srd521.NewFamiliar(tc.familiar, "caster", "cast"); again != bond {
				t.Fatalf("the bond changed: %+v", bond)
			}
		})
	}
	hit := &srd521.AttackReceipt{Damage: 9, DamageType: "fire"}
	if wardResistance(nil, hit); hit.Damage != 9 {
		t.Fatalf("no familiar: %d", hit.Damage)
	}
}
