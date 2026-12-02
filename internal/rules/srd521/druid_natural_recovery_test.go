package srd521

import (
	"slices"
	"testing"
)

// #672: the budget is half the Druid level rounded up, entries are canonical,
// and a Long Rest entry takes no recovery choice.
func TestNaturalRecoveryBudgetAndEntries(t *testing.T) {
	for level, want := range map[int]int{6: 3, 7: 4, 9: 5, 10: 5, 11: 6, 20: 10} {
		if got := NaturalRecoveryBudget(level); got != want {
			t.Errorf("level %d: budget %d, want %d", level, got, want)
		}
	}
	if got := ShortRestNaturalRecoveryEntry("hit-dice-1", []int{2, 1, 1}); got != "hit-dice-1+natural-recovery=1,1,2" {
		t.Fatalf("entry %q", got)
	}
	if rest, levels, ok := ParseShortRestNaturalRecovery("hit-dice-1+natural-recovery=1,1,2"); !ok || rest != "hit-dice-1" || !slices.Equal(levels, []int{1, 1, 2}) {
		t.Fatalf("parse: %q %v %v", rest, levels, ok)
	}
	if rest, levels, ok := ParseShortRestNaturalRecovery("hit-dice-2"); !ok || rest != "hit-dice-2" || levels != nil {
		t.Fatalf("no choice: %q %v %v", rest, levels, ok)
	}
	for _, bad := range []string{"+natural-recovery=", "+natural-recovery=0", "+natural-recovery=6", "+natural-recovery=2,1", "+natural-recovery=1,,2", "+natural-recovery=a", "+natural-recovery=1,2,"} {
		if _, _, ok := ParseShortRestNaturalRecovery(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestNaturalRecoveryRecoversOnlyExpendedSlotsOnce(t *testing.T) {
	g := circleBuild(t, 6, "arid")
	g.build.Features.SlotsSpent = []int{2, 1, 1}
	sheet := g.sheet()
	for name, levels := range map[string][]int{"over budget": {1, 3}, "too many": {1, 1, 1, 1}, "not expended": {2, 2}} {
		if NaturalRecoveryRecoverReason(&g.build, sheet, levels) == "" {
			t.Errorf("%s allowed", name)
		}
	}
	r, err := FeatureShortRest(&g.build, sheet, "+natural-recovery=1,2", "rest", 100, nil)
	if err != nil || g.build.Features.NaturalRecoverySlotsSpent != 1 || !slices.Equal(g.build.Features.SlotsSpent, []int{1, 0, 1}) || len(r.Recovered) != 2 {
		t.Fatalf("recover: %+v %v ledger %+v", r, err, g.build.Features)
	}
	// The free cast is its own use.
	if g.build.Features.NaturalRecoverySpent != 0 {
		t.Error("slot recovery spent the free cast")
	}
	if _, err := FeatureShortRest(&g.build, sheet, "+natural-recovery=1", "rest-2", 200, nil); err == nil {
		t.Error("a second recovery before a Long Rest")
	}
	// A refused choice changes nothing, and a Long Rest takes no choice.
	h := circleBuild(t, 6, "arid")
	h.build.Features.SlotsSpent = []int{1}
	before := h.build.Features.clone()
	if _, err := FeatureShortRest(&h.build, h.sheet(), "+natural-recovery=1,1", "rest", 100, nil); err == nil || h.build.Features.NaturalRecoverySlotsSpent != 0 || !slices.Equal(h.build.Features.SlotsSpent, before.SlotsSpent) {
		t.Errorf("refused: %v %+v", err, h.build.Features)
	}
	if _, err := FeatureLongRest(&h.build, h.sheet(), "+natural-recovery=1", "long", 100); err == nil {
		t.Error("a Long Rest took a Natural Recovery choice")
	}
	// Level 5, no Circle of the Land and another class cannot.
	level5 := circleBuild(t, 5, "arid")
	level5.build.Features.SlotsSpent = []int{2}
	if _, err := FeatureShortRest(&level5.build, level5.sheet(), "+natural-recovery=1", "rest", 100, nil); err == nil {
		t.Error("level 5 recovered")
	}
	for name, edit := range map[string]func(*Build){
		"no subclass": func(b *Build) { b.Features.Subclass, b.Features.Land = "", "" },
		"a Cleric":    func(b *Build) { b.Class = "cleric" },
	} {
		x := circleBuild(t, 6, "arid")
		x.build.Features.SlotsSpent = []int{2}
		sheet := x.sheet()
		edit(&x.build)
		if reason := NaturalRecoveryRecoverReason(&x.build, sheet, []int{1}); reason == "" {
			t.Errorf("%s recovered", name)
		}
	}
}
