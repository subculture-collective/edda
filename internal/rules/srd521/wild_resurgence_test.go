package srd521

import (
	"strings"
	"testing"
)

// resurgenceBuild is a Druid fixture of level with known forms and the given
// spent Wild Shape uses and slots.
func resurgenceBuild(t *testing.T, level, wildShapeSpent int, slotsSpent ...int) (*featureBuild, *CharacterSheet) {
	t.Helper()
	f := druidBuild(t, level, "wolf")
	f.build.Features.WildShapeSpent, f.build.Features.SlotsSpent = wildShapeSpent, slotsSpent
	return f, f.sheet()
}

func TestWildResurgenceSlotForUse(t *testing.T) {
	// A level 5 Druid has 2 Wild Shape uses; none left means both spent.
	f, sheet := resurgenceBuild(t, 5, 2)
	r, err := UseWildResurgenceUse(&f.build, sheet, 3)
	if err != nil || r.UsesBefore != 0 || r.UsesAfter != 1 || r.SlotsBefore != 2 || r.SlotsAfter != 1 {
		t.Fatalf("%+v %v", r, err)
	}
	if got := resourceMap(f.sheet()); got[FeatureWildShape] != "1/2" || got["spell-slot-3"] != "1/2" || got["spell-slot-1"] != "4/4" {
		t.Errorf("after: %v", got)
	}
	// With a use left, nothing is given for a slot and nothing changes.
	again := f.sheet()
	before := f.build.Features.clone()
	if _, err := UseWildResurgenceUse(&f.build, again, 3); err == nil || !strings.Contains(err.Error(), "none left") {
		t.Fatalf("a use remained: %v", err)
	}
	if got := f.build.Features; got.WildShapeSpent != before.WildShapeSpent || len(got.SlotsSpent) != len(before.SlotsSpent) {
		t.Errorf("a refusal changed the ledger: %+v", got)
	}
	// Refusals leave the ledger as it was.
	for name, c := range map[string]struct {
		level, slot int
		spent       int
		slots       []int
	}{
		"before level 5":  {4, 1, 2, nil},
		"slot level zero": {5, 0, 2, nil},
		"slot level ten":  {5, 10, 2, nil},
		"no such slot":    {5, 4, 2, nil},
		"slot all spent":  {5, 1, 2, []int{4}},
	} {
		f, sheet := resurgenceBuild(t, c.level, c.spent, c.slots...)
		if _, err := UseWildResurgenceUse(&f.build, sheet, c.slot); err == nil {
			t.Errorf("%s: converted", name)
		}
	}
	// A created slot is spent first.
	f, _ = resurgenceBuild(t, 5, 2)
	f.build.Features.CreatedSlots = []int{1}
	if _, err := UseWildResurgenceUse(&f.build, f.sheet(), 1); err != nil || len(f.build.Features.CreatedSlots) != 0 || len(f.build.Features.SlotsSpent) != 0 {
		t.Errorf("created slot first: %+v %v", f.build.Features, err)
	}
}

func TestWildResurgenceUseForSlot(t *testing.T) {
	f, sheet := resurgenceBuild(t, 5, 0)
	r, err := UseWildResurgenceSlot(&f.build, sheet, 0)
	if err != nil || r.SlotLevel != 1 || r.UsesBefore != 2 || r.UsesAfter != 1 || r.SlotsAfter != 5 {
		t.Fatalf("%+v %v", r, err)
	}
	got := resourceMap(f.sheet())
	if got[FeatureWildShape] != "1/2" || got["created-slot-1"] != "1/1" || got["wild-resurgence-slot"] != "0/1" {
		t.Errorf("after: %v", got)
	}
	// Once until a Long Rest, even with another use left.
	if _, err := UseWildResurgenceSlot(&f.build, f.sheet(), 1); err == nil || !strings.Contains(err.Error(), "Long Rest") {
		t.Fatalf("second conversion: %v", err)
	}
	// A Long Rest gives the lock back and takes the created slot away.
	changes := RecoverClassResources(&f.build, f.sheet(), &RechargeEvent{Event: LongRestCompleted})
	if len(changes) == 0 || f.build.Features.CreatedSlots != nil || f.build.Features.WildResurgenceSpent != 0 {
		t.Errorf("after a Long Rest: %+v %v", f.build.Features, changes)
	}
	// A Short Rest regains one Wild Shape use but not the lock.
	f, sheet = resurgenceBuild(t, 5, 0)
	if _, err := UseWildResurgenceSlot(&f.build, sheet, 1); err != nil {
		t.Fatal(err)
	}
	RecoverClassResources(&f.build, f.sheet(), &RechargeEvent{Event: RestCompleted})
	if f.build.Features.WildResurgenceSpent != 1 {
		t.Error("a Short Rest unlocked Wild Resurgence")
	}
	for name, c := range map[string]struct{ level, spent, slot int }{
		"before level 5":       {4, 0, 1},
		"a higher slot":        {5, 0, 2},
		"no use left":          {5, 2, 1},
		"an exhausted level 1": {5, 2, 0},
	} {
		f, sheet := resurgenceBuild(t, c.level, c.spent)
		if _, err := UseWildResurgenceSlot(&f.build, sheet, c.slot); err == nil {
			t.Errorf("%s: converted", name)
		}
	}
}

func TestNatureMagicianConvertsUsesToOneSlot(t *testing.T) {
	f, sheet := resurgenceBuild(t, 20, 0)
	r, err := UseNatureMagician(&f.build, sheet, 4)
	if err != nil || r.UsesConverted != 2 || r.UsesBefore != 4 || r.UsesAfter != 2 || r.SlotLevel != 4 {
		t.Fatalf("%+v %v", r, err)
	}
	got := resourceMap(f.sheet())
	if got[FeatureWildShape] != "2/4" || got["created-slot-4"] != "1/1" || got["nature-magician"] != "0/1" {
		t.Errorf("after: %v", got)
	}
	// Once until a Long Rest, and Wild Resurgence's lock is separate.
	if _, err := UseNatureMagician(&f.build, f.sheet(), 2); err == nil {
		t.Error("a second conversion before a Long Rest")
	}
	if _, err := UseWildResurgenceSlot(&f.build, f.sheet(), 1); err != nil {
		t.Errorf("Wild Resurgence is locked by Nature Magician: %v", err)
	}
	for name, c := range map[string]struct{ level, spent, slot int }{
		"before level 20":    {19, 0, 2},
		"an odd level":       {20, 0, 3},
		"level nine":         {20, 0, 9},
		"level zero":         {20, 0, 0},
		"too few unexpended": {20, 2, 6},
		"none unexpended":    {20, 4, 2},
	} {
		f, sheet := resurgenceBuild(t, c.level, c.spent)
		if _, err := UseNatureMagician(&f.build, sheet, c.slot); err == nil {
			t.Errorf("%s: converted", name)
		}
	}
	// Four uses make a level 8 slot.
	f, sheet = resurgenceBuild(t, 20, 0)
	if r, err := UseNatureMagician(&f.build, sheet, 8); err != nil || r.UsesAfter != 0 {
		t.Errorf("level 8: %+v %v", r, err)
	}
}

func TestDruidConversionLedgerIsValidated(t *testing.T) {
	for name, c := range map[string]struct {
		level int
		set   func(*FeatureFixture)
	}{
		"a created slot before level 5":      {4, func(f *FeatureFixture) { f.CreatedSlots = []int{1} }},
		"a created level 9 slot":             {20, func(f *FeatureFixture) { f.CreatedSlots = []int{0, 0, 0, 0, 0, 0, 0, 0, 1} }},
		"three created slots":                {20, func(f *FeatureFixture) { f.CreatedSlots = []int{3} }},
		"a Resurgence lock before level 5":   {4, func(f *FeatureFixture) { f.WildResurgenceSpent = 1 }},
		"a Nature Magician lock before 20":   {19, func(f *FeatureFixture) { f.NatureMagicianSpent = 1 }},
		"a Resurgence lock over its maximum": {5, func(f *FeatureFixture) { f.WildResurgenceSpent = 2 }},
	} {
		f := druidBuild(t, c.level, "wolf")
		c.set(f.build.Features)
		if _, err := f.project(); err == nil {
			t.Errorf("%s projected", name)
		}
	}
	// Another class holds none of them.
	f := resourceBuild(t, "cleric", 20, 10)
	f.build.Features.CreatedSlots = []int{1}
	if _, err := f.project(); err == nil {
		t.Error("a Cleric with a created slot projected")
	}
	f = resourceBuild(t, "cleric", 20, 10)
	f.build.Features.NatureMagicianSpent = 1
	if _, err := f.project(); err == nil {
		t.Error("a Cleric with a Nature Magician lock projected")
	}
}
