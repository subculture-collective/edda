package srd521

import "testing"

type dragonStrikeDice struct{ values []int }

func (d *dragonStrikeDice) Intn(n int) int {
	if len(d.values) == 0 {
		return -1
	}
	v := d.values[0]
	d.values = d.values[1:]
	return v
}

func TestDraconicSpiritRend(t *testing.T) {
	for _, tc := range []struct {
		name string
		slot int
		want int
	}{
		{"slot five", 5, 2}, {"slot six", 6, 3}, {"slot nine", 9, 4},
		{"too low", 4, 0}, {"too high", 10, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := DraconicSpiritRendCount(tc.slot); got != tc.want {
				t.Fatalf("Rend count = %d, want %d", got, tc.want)
			}
		})
	}
	r, err := ResolveDraconicSpiritRend(5, 8, 17, IncomingAttack{}, &dragonStrikeDice{values: []int{14, 2}})
	if err != nil || r.Outcome != "hit" || r.Total != 23 || r.Damage != 12 || r.DamageType != "piercing" || r.DamageModifier != 9 || len(r.DamageDice) != 1 || r.DamageDice[0] != 3 {
		t.Fatalf("Rend = %+v, %v", r, err)
	}
	miss, err := ResolveDraconicSpiritRend(6, 1, 20, IncomingAttack{}, &dragonStrikeDice{values: []int{0}})
	if err != nil || miss.Outcome != "miss" || miss.Damage != 0 || len(miss.DamageDice) != 0 {
		t.Fatalf("miss = %+v, %v", miss, err)
	}
	if _, err := ResolveDraconicSpiritRend(5, 8, 17, IncomingAttack{}, &dragonStrikeDice{values: []int{14, 6}}); err == nil {
		t.Fatal("accepted d6 7")
	}
}

func TestDraconicSpiritBreath(t *testing.T) {
	r, err := RollDraconicSpiritBreath("fire", &dragonStrikeDice{values: []int{2, 3}})
	if err != nil || r.Type != "fire" || r.Total != 7 || len(r.Dice) != 2 || r.Dice[0] != 3 || r.Dice[1] != 4 {
		t.Fatalf("breath = %+v, %v", r, err)
	}
	for _, kind := range []string{"thunder", "", "Fire"} {
		if _, err := RollDraconicSpiritBreath(kind, &dragonStrikeDice{}); err == nil {
			t.Errorf("accepted %q", kind)
		}
	}
}
