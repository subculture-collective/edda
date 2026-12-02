package srd521

import (
	"fmt"
	"slices"
	"testing"
)

// The Sorcerer's slot capacity comes from its own class level, in all nine
// columns (#1182; SRD 5.2.1 PDF pp. 64 and 104).
func TestSorcererSlotCapacityFollowsTheSorcererLevel(t *testing.T) {
	// The named positive: Sorcerer 3 has four level 1 and two level 2 slots.
	got := resourceMap(resourceBuild(t, "sorcerer", 3, 16).sheet())
	if got["spell-slot-1"] != "4/4" || got["spell-slot-2"] != "2/2" || got["spell-slot-3"] != "" {
		t.Fatalf("Sorcerer 3: %v", got)
	}
	// Every level and column; no tenth column exists.
	for level := 1; level <= 20; level++ {
		sheet := resourceBuild(t, "sorcerer", level, 16).sheet()
		for i, n := range fullCasterRows[level-1] {
			id := fmt.Sprintf("spell-slot-%d", i+1)
			want := ""
			if n > 0 {
				want = fmt.Sprintf("%d/%d", n, n)
			}
			if resourceMap(sheet)[id] != want {
				t.Errorf("Sorcerer %d %s = %q, want %q", level, id, resourceMap(sheet)[id], want)
			}
		}
		if resourceMap(sheet)["spell-slot-10"] != "" {
			t.Errorf("Sorcerer %d has a tenth slot level", level)
		}
	}
	// Every slot row is the Sorcerer spellcasting source, apart from the
	// Sorcery Points that Font of Magic owns.
	sheet := resourceBuild(t, "sorcerer", 5, 16).sheet()
	for _, r := range sheet.Resources {
		switch {
		case len(r.ID) >= 10 && r.ID[:10] == "spell-slot" && r.SourceID != sorcererSpellcastingSource:
			t.Errorf("%s source %s", r.ID, r.SourceID)
		case r.ID == ResourceSorceryPoints && r.SourceID != fontOfMagicSource:
			t.Errorf("Sorcery Points source %s", r.SourceID)
		}
	}
}

// Slots are never taken from the total character level, a slot above the table
// or a combination the rules do not cover.
func TestSorcererSlotNegatives(t *testing.T) {
	// A Fighter 4 / Sorcerer 3 has one Spellcasting class: its own table at its
	// own level, not the total-level (7) row.
	slots, err := MulticlassSpellSlots([]ClassLevel{{"fighter", 4}, {"sorcerer", 3}})
	if err != nil || slots != FullCasterSlots(3) || slots == FullCasterSlots(7) {
		t.Fatalf("one caster: %v %v", slots, err)
	}
	// Two casters use the shared Multiclass Spellcaster row, never the sum of
	// two independent tables.
	both, err := MulticlassSpellSlots([]ClassLevel{{"sorcerer", 3}, {"cleric", 3}})
	if err != nil || both != FullCasterSlots(6) || both == [9]int{8, 4} {
		t.Fatalf("two casters: %v %v", both, err)
	}
	// Unknown classes and levels fail closed; they never fall back to the
	// first class's slots.
	for _, levels := range [][]ClassLevel{{{"artificer", 1}, {"sorcerer", 3}}, {{"sorcerer", 21}}, {{"sorcerer", 0}}, {{"sorcerer", 3}, {"sorcerer", 3}, {"cleric", 15}}} {
		if got, err := MulticlassSpellSlots(levels); err == nil {
			t.Errorf("%+v gave %v", levels, got)
		}
	}
	// The saved ledger refuses a tenth slot level, a column the level lacks and
	// more spent than the table has.
	for reason, spent := range map[string][]int{"slot 10": make([]int, 10), "level 3 slots at Sorcerer 3": {0, 0, 1}, "over capacity": {5}, "negative": {-1}} {
		f := resourceBuild(t, "sorcerer", 3, 16)
		f.build.Features.SlotsSpent = spent
		if _, err := f.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
	// A multiclass fixture whose first class is the unsupported Wizard fails.
	if _, err := projectMulticlass(multiclassBuild("sorcerer", ClassLevel{"wizard", 3}), 4, 30, clericLevelXP[4]); err == nil {
		t.Error("an unsupported first class projected slots")
	}
}

// A completed Long Rest restores expended ordinary slots once, the Sorcery
// Points that are a separate source in the same event, and nothing else.
func TestSorcererSlotRecovery(t *testing.T) {
	f := resourceBuild(t, "sorcerer", 5, 16)
	f.build.Features.SlotsSpent = []int{4, 2, 1}
	f.build.Features.SorceryPointsSpent = 3
	sheet := f.sheet()
	if got := resourceMap(sheet); got["spell-slot-1"] != "0/4" || got["spell-slot-2"] != "1/3" || got["spell-slot-3"] != "1/2" || got[ResourceSorceryPoints] != "2/5" {
		t.Fatalf("spent: %v", got)
	}
	// A Short Rest recovers no slot.
	if r, err := FeatureShortRest(&f.build, sheet, "", "short", 0, nil); err != nil || slices.ContainsFunc(r.Recovered, func(c ResourceChange) bool { return len(c.ID) > 10 && c.ID[:10] == "spell-slot" }) || !slices.Equal(f.build.Features.SlotsSpent, []int{4, 2, 1}) {
		t.Fatalf("short rest: %+v %v %v", r, err, f.build.Features.SlotsSpent)
	}
	r, err := FeatureLongRest(&f.build, sheet, "", "long", 0)
	if err != nil || f.build.Features.SlotsSpent != nil || f.build.Features.SorceryPointsSpent != 0 {
		t.Fatalf("long rest: %+v %v %+v", r, err, f.build.Features)
	}
	ids := []string{}
	for _, c := range r.Recovered {
		ids = append(ids, c.ID)
	}
	for _, want := range []string{"spell-slot-1", "spell-slot-2", "spell-slot-3", ResourceSorceryPoints} {
		if !slices.Contains(ids, want) {
			t.Errorf("did not recover %s: %v", want, ids)
		}
	}
	// The same completed rest event recovers nothing a second time, and an
	// interrupted or previewed one recovers nothing at all.
	if again := RecoverClassResources(&f.build, sheet, r.Recharge); len(again) != 0 {
		t.Fatalf("recovered twice: %+v", again)
	}
	f.build.Features.SlotsSpent = []int{1}
	for _, event := range []*RechargeEvent{nil, {Event: "rest-interrupted"}, {Event: "rest-previewed"}} {
		if got := RecoverClassResources(&f.build, sheet, event); got != nil || !slices.Equal(f.build.Features.SlotsSpent, []int{1}) {
			t.Errorf("event %+v recovered %+v", event, got)
		}
	}
}
