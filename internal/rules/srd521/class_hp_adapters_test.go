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

// Every adjacent row uses the chosen class's die, including the last
// transition to total 20. Reject forged saved fixed gains and die faces.
func TestClassHPAdaptersAdjacentRows(t *testing.T) {
	for _, tc := range []struct {
		class      string
		die, fixed int
	}{{"ranger", 10, 6}, {"wizard", 6, 4}, {"sorcerer", 6, 4}, {"warlock", 8, 5}} {
		for from := 1; from < 20; from++ {
			b := multiclassBuild(tc.class, ClassLevel{tc.class, from})
			b.Multiclass.Enter.Skill = ""
			hp := tc.die + 2 + (from-1)*(tc.fixed+2)
			xp := clericLevelXP[from+1]
			sheet, err := projectMulticlass(b, from, hp, xp)
			if err != nil {
				t.Fatalf("%s %d: %v", tc.class, from, err)
			}
			r, err := Advance(&b, sheet, from, "fixed", nil)
			if err != nil || r.HPGain != tc.fixed+2 || r.ClassLevel != from+1 || b.HitDice != from+1 {
				t.Fatalf("%s %d: %+v %v", tc.class, from, r, err)
			}
			after, err := projectMulticlass(b, from+1, hp+r.HPGain, xp)
			if err != nil || resourceMax(after, fmt.Sprintf("hit-dice-d%d", tc.die)) != from+1 {
				t.Fatalf("%s %d: %v", tc.class, from, err)
			}
			for _, wrong := range []int{4, 5, 6, tc.die} {
				if wrong == tc.fixed {
					continue
				}
				b.Advancement.Die = wrong
				if _, err := projectMulticlass(b, from+1, hp+wrong+2, xp); err == nil {
					t.Fatalf("%s accepted fixed %d", tc.class, wrong)
				}
			}
			b.Advancement.Choice = "roll"
			b.Advancement.Die = tc.die + 1
			if _, err := projectMulticlass(b, from+1, hp+tc.die+3, xp); err == nil {
				t.Fatal("out-of-range die")
			}
		}
	}
}
