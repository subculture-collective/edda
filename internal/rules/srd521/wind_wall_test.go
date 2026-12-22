package srd521

import "testing"

func TestWindDeflects(t *testing.T) {
	for _, c := range []struct {
		name, damage string
		want         bool
	}{
		{"Longbow", "piercing", true},
		{"Sling", "Bludgeoning", true},
		{"Handaxe", "slashing", true},
		{"Boulder", "bludgeoning", false},
		{"Radiant Flame", "radiant", false},
	} {
		if WindDeflects(c.name, c.damage) != c.want {
			t.Errorf("%s (%s)", c.name, c.damage)
		}
	}
	// A deflected missile misses even on a natural 20; the attack behind no
	// wall hits.
	for _, walled := range []bool{true, false} {
		r, err := resolveAttackRoll("srd-5.2.1", "Longbow", derived(term("Dexterity", 2, "x")), 2, 8, "piercing", 12, IncomingAttack{WindWall: walled}, fixedRoll(19))
		if err != nil || r.WindWall != walled || (r.Outcome == "miss") != walled || (r.Damage == 0) != walled {
			t.Fatalf("walled=%v: %+v %v", walled, r, err)
		}
	}
}

type fixedRoll int

func (f fixedRoll) Intn(n int) int { return min(int(f), n-1) }
