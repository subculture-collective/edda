package srd521

import (
	"slices"
	"testing"
)

// Arcane Recovery: once a Long Rest, as a Short Rest finishes, slots of level 5
// or lower with a combined level of half the Wizard level, rounded up.
func TestArcaneRecoveryBudgetAndRefusals(t *testing.T) {
	for level, want := range map[int]int{1: 1, 2: 1, 3: 2, 9: 5, 20: 10} {
		if got := ArcaneRecoveryBudget(level); got != want {
			t.Errorf("level %d recovers %d, want %d", level, got, want)
		}
	}
	wizard := func(level int, spent ...int) *featureBuild {
		g := wizardAt(t, level)
		g.build.Features.SlotsSpent = spent
		return g
	}
	for _, tc := range []struct {
		name   string
		build  *featureBuild
		levels []int
		want   string
	}{
		{"nothing chosen", wizard(5), nil, ""},
		{"within the budget", wizard(5, 1, 1), []int{1, 2}, ""},
		{"over the budget", wizard(5, 2, 2), []int{2, 2}, "The slots you recover can have a combined level of at most 3 (half your Wizard level, rounded up); you chose 4."},
		{"a slot that isn't spent", wizard(5, 1), []int{2}, "Only 0 of your level 2 spell slots are expended; you chose 1."},
		{"a level 6 slot", wizard(20, 0, 0, 0, 0, 0, 1), []int{6}, "Arcane Recovery recovers slots of level 5 or lower."},
		{"another class", sorcerer(t, 5, 16), []int{1}, "Arcane Recovery needs a Wizard studying its own spellbook."},
	} {
		if got := ArcaneRecoveryRecoverReason(&tc.build.build, tc.build.sheet(), tc.levels); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}

	g := wizard(5, 2, 1)
	r := &EffectReceipt{}
	applyArcaneRecovery(&g.build, g.sheet(), []int{2, 1}, r)
	if !slices.Equal(g.build.Features.SlotsSpent, []int{1}) || g.build.Features.ArcaneRecoverySpent != 1 || len(r.Recovered) != 2 || r.Recovered[0].Before != 2 || r.Recovered[0].After != 3 {
		t.Fatalf("recovered: %+v %+v", g.build.Features, r.Recovered)
	}
	if got := ArcaneRecoveryRecoverReason(&g.build, g.sheet(), []int{1}); got != "You already recovered spell slots with Arcane Recovery since your last Long Rest." {
		t.Errorf("a second use: %q", got)
	}
}
