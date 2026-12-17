package srd521

import (
	"fmt"
	"testing"
)

type hpAdapterDice struct{ n, calls int }

func (d *hpAdapterDice) Intn(n int) int { d.n = n; d.calls++; return 0 }

// Exact source operands owned by #979, #1173, #1759 and #1483.
func TestClassHPAdapters(t *testing.T) {
	for _, tc := range []struct {
		class      string
		die, fixed int
	}{{"ranger", 10, 6}, {"sorcerer", 6, 4}, {"wizard", 6, 4}, {"warlock", 8, 5}} {
		t.Run(tc.class, func(t *testing.T) {
			first := multiclassBuild(tc.class, ClassLevel{tc.class, 1})
			first.Multiclass.Enter.Skill = ""
			sheet, err := projectMulticlass(first, 1, tc.die+2, 0)
			id := fmt.Sprintf("hit-dice-d%d", tc.die)
			if err != nil || sheet.MaxHP.Value != tc.die+2 || resourceMax(sheet, id) != 1 {
				t.Fatalf("first class: %+v %v", sheet, err)
			}
			if _, err := projectMulticlass(first, 1, tc.fixed+2, 0); err == nil {
				t.Fatal("first class cannot use the later fixed gain")
			}
			for _, choice := range []string{"fixed", "roll"} {
				b := multiclassBuild(tc.class, ClassLevel{"fighter", 4})
				b.Abilities["constitution"] = 3
				p, err := projectMulticlass(b, 4, 12, 6500)
				if err != nil {
					t.Fatal(err)
				}
				dice := new(hpAdapterDice)
				r, err := Advance(&b, p, 4, choice, dice)
				if err != nil {
					t.Fatal(err)
				}
				wantDie, wantGain := tc.fixed, max(1, tc.fixed-4)
				if choice == "roll" {
					wantDie, wantGain = 1, 1
					if dice.n != tc.die || dice.calls != 1 {
						t.Fatalf("wrong roll: %+v", dice)
					}
				} else if dice.calls != 0 {
					t.Fatal("fixed HP rolled")
				}
				after, err := projectMulticlass(b, 5, 12+wantGain, 6500)
				if err != nil || after.MaxHP.Value != 12+wantGain || resourceMax(after, id) < 1 || r.ClassLevel != 1 || r.Die != wantDie || r.HPGain != wantGain {
					t.Fatalf("later-class %s: %+v %+v %v", choice, after, r, err)
				}
			}
		})
	}
}
