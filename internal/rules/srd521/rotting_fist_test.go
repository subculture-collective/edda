package srd521

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

// #1709: every full 24 hours under a Rotting Fist's curse takes 3d6 from the Hit Point
// maximum. Another curse takes nothing.
func TestRottingFistDays(t *testing.T) {
	c := Curse{ID: "c", Source: RottingFistSource, StartedAt: 100}
	for now, want := range map[int]int{0: 0, 100: 0, 86499: 0, 86500: 1, 172899: 1, 172900: 2, 864100: 10} {
		if got := c.DaysDue(now); got != want {
			t.Fatalf("at %d: %d days due, want %d", now, got, want)
		}
	}
	c.Days = 1
	if c.Validate() != nil || c.DaysDue(86500) != 0 || c.DaysDue(172900) != 1 || c.NextToll() != 172900 {
		t.Fatalf("after one day: %+v", c)
	}
	touch := Curse{ID: "c", Source: CursedTouchSource, Days: 1}
	if touch.Validate() == nil || (Curse{ID: "c", Source: CursedTouchSource}).DaysDue(864100) != 0 {
		t.Fatal("a Rakshasa's curse takes no daily toll")
	}
}

func TestRottingFistLoss(t *testing.T) {
	for name, tc := range map[string]struct {
		maximum, held int
		faces         []int
		want          int
	}{
		"three sixes":                 {60, 0, []int{6, 6, 6}, 18},
		"three ones":                  {60, 0, []int{1, 1, 1}, 3},
		"the whole maximum":           {18, 0, []int{6, 6, 6}, 18},
		"never below 0":               {10, 0, []int{6, 6, 6}, 10},
		"beside Aid":                  {60, 5, []int{6, 6, 6}, 18},
		"Aid can't be all that stays": {20, 5, []int{6, 6, 6}, 14},
		"past all with Aid":           {17, 5, []int{6, 6, 6}, 17},
	} {
		t.Run(name, func(t *testing.T) {
			loss, err := RollRottingLoss(tc.maximum, tc.held, &faceDice{faces: slices.Clone(tc.faces)})
			if err != nil || loss.Amount != tc.want || !slices.Equal(loss.Rolls, tc.faces) {
				t.Fatalf("%+v %v", loss, err)
			}
		})
	}
	if _, err := RollRottingLoss(6, 5, &faceDice{faces: []int{1, 1, 1}}); err == nil {
		t.Fatal("took what only Aid lends")
	}
}

// What the same curse takes on later days adds to one reduction, which Greater
// Restoration ends as one. Any other source can't repeat its ID.
func TestRottingFistReductionGrows(t *testing.T) {
	first := HPMaxReduction{ID: "c", Source: RottingFistSource, Amount: 9}
	stored := AddHPMaxReduction([]HPMaxReduction{{ID: "drain", Source: prefix + "monsters/wight", Amount: 4}}, first)
	stored = AddHPMaxReduction(stored, HPMaxReduction{ID: "c", Source: RottingFistSource, Amount: 12})
	if len(stored) != 2 || stored[1].Amount != 21 || stored[0].Amount != 4 {
		t.Fatalf("%+v", stored)
	}
	if r, err := ResolveHPMaxReduction(30, 40, 0, stored, HPMaxReduction{ID: "c", Source: RottingFistSource, Amount: 5}, ""); err != nil || r.MaxHPAfter != 35 {
		t.Fatalf("a third day: %+v %v", r, err)
	}
	if _, err := ResolveHPMaxReduction(30, 40, 0, stored, HPMaxReduction{ID: "drain", Source: prefix + "monsters/wight", Amount: 5}, ""); err == nil {
		t.Fatal("a replayed drain was accepted")
	}
}

func TestRottingTollNotes(t *testing.T) {
	toll := NewRottingToll("m", "Mira", true)
	toll.Take(RottingLoss{Rolls: []int{6, 6, 6}, Amount: 18}, 80, 62, 50, false)
	toll.Take(RottingLoss{Rolls: []int{1, 1, 1}, Amount: 3}, 62, 59, 50, false)
	if toll.Days != 2 || toll.MaxHPBefore != 80 || toll.HPAfter != 50 || !strings.Contains(toll.Note(), "lowers Mira's Hit Point maximum by 21 (80 to 59)") {
		t.Fatalf("%+v %s", toll, toll.Note())
	}
	dies := NewRottingToll("m", "Mira", true)
	dies.Take(RottingLoss{Rolls: []int{6, 6, 6}, Amount: 9}, 9, 0, 0, true)
	kept := NewRottingToll("m", "Mira", true)
	kept.Keep(20, 30)
	guard, dead := NewRottingToll("g", "Guard", false), NewRottingToll("g", "Guard", false)
	guard.Wither(false)
	dead.Wither(true)
	for want, toll := range map[string]*RottingToll{"by 9, to 0, and Mira dies": dies, "Aura of Life keeps": kept, "withers Guard": guard, "kills Guard": dead} {
		if !strings.Contains(toll.Note(), want) {
			t.Fatalf("want %q: %s", want, toll.Note())
		}
	}
}

// #1709: a character under the curse regains no Hit Points from its own features, and
// its sheet says why.
func TestRottingFistStopsHealing(t *testing.T) {
	cursed := map[string]any{CursesKey: []Curse{{ID: "c", Source: RottingFistSource}}}
	stats := statsWith(t, "fighter1.json", cursed)
	sheet, err := Project(stats, 1, 5, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !IsRotting(stats) || NoHealing(stats) != RottingFistNoHealing || sheet.NoHealing() != RottingFistNoHealing || sheet.healed(7) != 5 || sheet.healedFrom(3, 7) != 3 {
		t.Fatalf("%+v", sheet.Curses)
	}
	if len(sheet.Curses) != 1 || sheet.Curses[0].Name != "Rotting Fist" || !strings.Contains(sheet.Curses[0].Effect, "3d6 every 24 hours") {
		t.Fatalf("sheet: %+v", sheet.Curses)
	}
	if reason := HitDiceReason(sheet, 1); !strings.Contains(reason, "Rest without spending Hit Dice") || HitDiceReason(sheet, 0) != "" {
		t.Fatalf("Hit Dice: %q", reason)
	}

	free, err := Project(statsWith(t, "fighter1.json", map[string]any{CursesKey: []Curse{{ID: "c", Source: CursedTouchSource}}}), 1, 5, 12, 0)
	if err != nil || free.NoHealing() != "" || free.healed(3) != 8 || free.healed(70) != 12 || len(free.Curses) != 1 || HitDiceReason(free, 1) != "" {
		t.Fatalf("another curse: %+v %v", free, err)
	}
	if (*CharacterSheet)(nil).NoHealing() != "" || IsRotting(nil) || NoHealing([]byte(`{}`)) != "" {
		t.Fatal("nobody is cursed")
	}
}

// A 20 on a Death Saving Throw restores 1 Hit Point, which the curse prevents: the roll
// is a success. A Stable character stays at 0.
func TestRottingFistDeathSaves(t *testing.T) {
	r, err := resolveDeathSave(DeathSaves{Successes: 1}, 40, "", "", &faceDice{faces: []int{20}}, false, false, false, true, Wards{}, "", nil)
	if err != nil || r.HPAfter != 0 || r.Outcome != "success" || r.After.Successes != 2 || !strings.Contains(r.Reason, RottingFistNoHealing) || !slices.Contains(r.SourceIDs, RottingFistSource) {
		t.Fatalf("%+v %v", r, err)
	}
	if r, err = resolveDeathSave(DeathSaves{Successes: 1}, 40, "", "", &faceDice{faces: []int{19}}, false, false, false, true, Wards{}, "", nil); err != nil || strings.Contains(r.Reason, RottingFistNoHealing) {
		t.Fatalf("an ordinary success: %+v %v", r, err)
	}
}

func TestLongRestRestores(t *testing.T) {
	drain := HPMaxReduction{ID: "d", Source: prefix + "monsters/wight", Amount: 7}
	weak := []AbilityReduction{
		{ID: "a", Source: prefix + "monsters/shadow", Ability: "strength", Amount: 2},
		{ID: "b", Source: prefix + "monsters/shadow", Ability: "strength", Amount: 1},
		{ID: "e", Source: prefix + "monsters/shadow", Ability: "constitution", Amount: 4, HPMaximum: 2},
	}
	for name, tc := range map[string]struct {
		keys map[string]any
		want RestRestoration
		note []string
	}{
		"nothing": {nil, RestRestoration{}, nil},
		"both": {map[string]any{HPMaxReductionsKey: []HPMaxReduction{drain}, AbilityReductionsKey: weak},
			RestRestoration{Maximum: 9, Abilities: []string{"strength", "constitution"}},
			[]string{"Your Hit Point maximum returns to normal (9 more).", "Your Strength, Constitution scores return to normal."}},
		"under the curse": {map[string]any{HPMaxReductionsKey: []HPMaxReduction{drain}, AbilityReductionsKey: weak[2:], CursesKey: []Curse{{ID: "c", Source: RottingFistSource}}},
			RestRestoration{Maximum: 2, Abilities: []string{"constitution"}, Kept: []HPMaxReduction{drain}, Cursed: true},
			[]string{"Your Constitution score returns to normal, which raises your Hit Point maximum by 2."}},
		"under another curse": {map[string]any{HPMaxReductionsKey: []HPMaxReduction{drain}, CursesKey: []Curse{{ID: "c", Source: CursedTouchSource}}},
			RestRestoration{Maximum: 7}, []string{"(7 more)"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := LongRestRestores(statsWith(t, "fighter1.json", tc.keys))
			if err != nil || !reflect.DeepEqual(got, tc.want) || got.Any() != (tc.want.Maximum > 0) {
				t.Fatalf("%+v %v", got, err)
			}
			for _, want := range tc.note {
				if !strings.Contains(got.Note(), want) {
					t.Fatalf("want %q: %s", want, got.Note())
				}
			}
			if tc.note == nil && got.Note() != "" {
				t.Fatalf("says %q", got.Note())
			}
		})
	}
}
