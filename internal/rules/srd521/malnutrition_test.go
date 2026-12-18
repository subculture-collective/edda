package srd521

import "testing"

func TestMalnutritionDailyBoundaries(t *testing.T) {
	for _, tc := range []struct {
		previous, portion, streak int
		save, automatic, unlock   bool
	}{
		{3, 0, 4, false, false, false}, {4, 0, 5, false, true, false}, {5, 0, 6, false, true, false},
		{5, 1, 0, true, false, false}, {5, 2, 0, false, false, false}, {5, 3, 0, false, false, false}, {5, 4, 0, false, false, true},
	} {
		r, err := ResolveNutritionDay(tc.previous, tc.portion)
		if err != nil || r.ZeroStreak != tc.streak || r.RequiresSave != tc.save || r.AutomaticExhaustion != tc.automatic || r.UnlockRecovery != tc.unlock {
			t.Fatal(tc, r, err)
		}
	}
	if _, err := ResolveNutritionDay(0, 5); err == nil {
		t.Fatal("invalid portion")
	}
	before := Exhaustion{Levels: []ExhaustionLevel{{ID: "mal", Source: MalnutritionSource, NonRemovable: true}, {ID: "water", Source: prefix + "rules-glossary/dehydration", NonRemovable: true}, {ID: "other", Source: prefix + "gameplay-toolbox/forced-march"}}}
	after, ids, err := UnlockMalnutrition(before)
	if err != nil || len(ids) != 1 || ids[0] != "mal" || after.Level() != before.Level() || after.Levels[0].NonRemovable || !after.Levels[1].NonRemovable || !before.Levels[0].NonRemovable {
		t.Fatal(after, ids, err)
	}
}
