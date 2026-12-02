package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
)

// resourceHP is the maximum HP of a fixture whose Constitution modifier is +2:
// the first-level Hit Die plus its modifier, then the fixed value plus the
// modifier for each later level.
func resourceHP(class string, level int) int {
	die, fixed := 8, 5
	switch class {
	case "fighter", "ranger", "paladin":
		die, fixed = 10, 6
	case "wizard", "sorcerer":
		die, fixed = 6, 4
	}
	return die + 2 + (level-1)*(fixed+2)
}

// resourceBuild is an entitled isolated fixture of class at level with
// Charisma charisma.
func resourceBuild(t *testing.T, class string, level, charisma int) *featureBuild {
	t.Helper()
	f := &featureBuild{t: t, name: fmt.Sprintf("%s%d", class, level), level: level, hp: resourceHP(class, level), xp: clericLevelXP[level], build: Build{
		Class: class, Armor: "none", HitDice: level, Skills: []string{"athletics", "arcana", "history"},
		Abilities: map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 12, "charisma": charisma},
		Features:  &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true, ArmorClass: 14},
	}}
	if class == "wizard" {
		f.build.Features.Spellbook = wizardBook(level)
	}
	return f
}

// resourceMap is the sheet's non-Hit-Dice resources as "id:current/maximum".
func resourceMap(sheet *CharacterSheet) map[string]string {
	out := map[string]string{}
	for _, r := range sheet.Resources {
		if r.ID != "hit-dice" {
			out[r.ID] = fmt.Sprintf("%d/%d", r.Current, r.Maximum)
		}
	}
	return out
}

func TestFighterResourcesFollowTheClassTable(t *testing.T) {
	for _, want := range []struct {
		level                      int
		secondWind, surge, indomit int
	}{
		{1, 2, 0, 0}, {2, 2, 1, 0}, {3, 2, 1, 0}, {4, 3, 1, 0}, {8, 3, 1, 0}, {9, 3, 1, 1}, {10, 4, 1, 1}, {12, 4, 1, 1}, {13, 4, 1, 2}, {16, 4, 1, 2}, {17, 4, 2, 3}, {20, 4, 2, 3},
	} {
		got := resourceMap(resourceBuild(t, "fighter", want.level, 10).sheet())
		expect := map[string]string{"second-wind": fmt.Sprintf("%d/%d", want.secondWind, want.secondWind)}
		if want.surge > 0 {
			expect["action-surge"] = fmt.Sprintf("%d/%d", want.surge, want.surge)
		}
		if want.indomit > 0 {
			expect["indomitable"] = fmt.Sprintf("%d/%d", want.indomit, want.indomit)
		}
		if fmt.Sprint(got) != fmt.Sprint(expect) {
			t.Errorf("fighter %d: %v, want %v", want.level, got, expect)
		}
	}
}

func TestBardicInspirationCapacityAndDie(t *testing.T) {
	for _, want := range []struct {
		level, charisma int
		uses, die       int
	}{
		{1, 8, 1, 6},    // a negative modifier still gives one use
		{1, 10, 1, 6},   // modifier 0
		{1, 12, 1, 6},   // modifier +1
		{1, 16, 3, 6},   // modifier +3
		{4, 20, 5, 6},   // modifier +5
		{5, 16, 3, 8},   // the die grows at level 5
		{9, 16, 3, 8},   //
		{10, 14, 2, 10}, // d10 at level 10
		{14, 14, 2, 10},
		{15, 14, 2, 12}, // d12 at level 15
		{20, 20, 5, 12},
	} {
		sheet := resourceBuild(t, "bard", want.level, want.charisma).sheet()
		var found *Resource
		for i, r := range sheet.Resources {
			if r.ID == FeatureBardicInspiration {
				found = &sheet.Resources[i]
			}
		}
		label := fmt.Sprintf("Bardic Inspiration (d%d)", want.die)
		if found == nil || found.Maximum != want.uses || found.Current != want.uses || found.Label != label {
			t.Errorf("bard %d CHA %d: %+v, want %d uses %s", want.level, want.charisma, found, want.uses, label)
		}
	}
}

// independent copy of the full caster slot table (SRD 5.2.1 PDF pp. 32 and 36)
var fullCasterRows = [20][9]int{
	{2}, {3}, {4, 2}, {4, 3}, {4, 3, 2}, {4, 3, 3}, {4, 3, 3, 1}, {4, 3, 3, 2}, {4, 3, 3, 3, 1}, {4, 3, 3, 3, 2},
	{4, 3, 3, 3, 2, 1}, {4, 3, 3, 3, 2, 1}, {4, 3, 3, 3, 2, 1, 1}, {4, 3, 3, 3, 2, 1, 1}, {4, 3, 3, 3, 2, 1, 1, 1}, {4, 3, 3, 3, 2, 1, 1, 1},
	{4, 3, 3, 3, 2, 1, 1, 1, 1}, {4, 3, 3, 3, 3, 1, 1, 1, 1}, {4, 3, 3, 3, 3, 2, 1, 1, 1}, {4, 3, 3, 3, 3, 2, 2, 1, 1},
}

func TestBardAndClericProjectEverySlotColumn(t *testing.T) {
	for _, class := range []string{"bard", "cleric", "druid", "wizard", "sorcerer"} {
		for level := 1; level <= 20; level++ {
			sheet := resourceBuild(t, class, level, 16).sheet()
			got := map[string]string{}
			for id, value := range resourceMap(sheet) {
				if len(id) > 10 && id[:10] == "spell-slot" {
					got[id] = value
				}
			}
			want := map[string]string{}
			for i, n := range fullCasterRows[level-1] {
				if n > 0 {
					want[fmt.Sprintf("spell-slot-%d", i+1)] = fmt.Sprintf("%d/%d", n, n)
				}
			}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Errorf("%s %d slots %v, want %v", class, level, got, want)
			}
			if got := FullCasterSlots(level); got != fullCasterRows[level-1] {
				t.Errorf("FullCasterSlots(%d) = %v", level, got)
			}
		}
	}
	// The issue's named rows.
	if got := resourceMap(resourceBuild(t, "bard", 3, 16).sheet()); got["spell-slot-1"] != "4/4" || got["spell-slot-2"] != "2/2" || got["spell-slot-3"] != "" {
		t.Errorf("bard 3: %v", got)
	}
	if got := resourceMap(resourceBuild(t, "bard", 18, 16).sheet()); got["spell-slot-5"] != "3/3" || got["spell-slot-9"] != "1/1" || got["spell-slot-1"] != "4/4" {
		t.Errorf("bard 18: %v", got)
	}
}

func TestDruidWildShapeCapacity(t *testing.T) {
	for level, want := range map[int]string{1: "", 2: "2/2", 5: "2/2", 6: "3/3", 16: "3/3", 17: "4/4", 20: "4/4"} {
		if got := resourceMap(resourceBuild(t, "druid", level, 10).sheet())[FeatureWildShape]; got != want {
			t.Errorf("druid %d: %q, want %q", level, got, want)
		}
	}
}

func TestOnlyTheClassTableHasResources(t *testing.T) {
	// A Cleric has no Wild Shape or Bardic Inspiration and a Druid has no Bardic Inspiration.
	for class, absent := range map[string][]string{"cleric": {"wild-shape", "bardic-inspiration", "second-wind"}, "druid": {"bardic-inspiration"}, "bard": {"wild-shape", "second-wind"}, "fighter": {"spell-slot-1", "wild-shape"}} {
		got := resourceMap(resourceBuild(t, class, 20, 20).sheet())
		for _, id := range absent {
			if _, ok := got[id]; ok {
				t.Errorf("%s has %s", class, id)
			}
		}
	}
}

func TestClassResourceLedgerIsValidated(t *testing.T) {
	for reason, c := range map[string]struct {
		class string
		level int
		set   func(*FeatureFixture)
	}{
		"second wind over capacity":     {"fighter", 3, func(f *FeatureFixture) { f.SecondWindSpent = 3 }},
		"negative second wind":          {"fighter", 3, func(f *FeatureFixture) { f.SecondWindSpent = -1 }},
		"action surge before level two": {"fighter", 1, func(f *FeatureFixture) { f.ActionSurgeSpent = 1 }},
		"two surges at level sixteen":   {"fighter", 16, func(f *FeatureFixture) { f.ActionSurgeSpent = 2 }},
		"indomitable before level nine": {"fighter", 8, func(f *FeatureFixture) { f.IndomitableSpent = 1 }},
		"indomitable over capacity":     {"fighter", 12, func(f *FeatureFixture) { f.IndomitableSpent = 2 }},
		"inspiration over capacity":     {"bard", 3, func(f *FeatureFixture) { f.InspirationSpent = 4 }},
		"wild shape at level one":       {"druid", 1, func(f *FeatureFixture) { f.WildShapeSpent = 1 }},
		"wild shape over capacity":      {"druid", 5, func(f *FeatureFixture) { f.WildShapeSpent = 3 }},
		"an absent slot":                {"bard", 3, func(f *FeatureFixture) { f.SlotsSpent = []int{0, 0, 1} }},
		"slots over capacity":           {"cleric", 3, func(f *FeatureFixture) { f.SlotsSpent = []int{5} }},
		"negative slots":                {"cleric", 3, func(f *FeatureFixture) { f.SlotsSpent = []int{-1} }},
		"ten slot levels":               {"cleric", 20, func(f *FeatureFixture) { f.SlotsSpent = make([]int, 10) }},
		"a druid has no level 4 slots":  {"druid", 5, func(f *FeatureFixture) { f.SlotsSpent = []int{0, 0, 0, 1} }},
		"a fighter has no slots":        {"fighter", 5, func(f *FeatureFixture) { f.SlotsSpent = []int{1} }},
		"a cleric has no Wild Shape":    {"cleric", 5, func(f *FeatureFixture) { f.WildShapeSpent = 1 }},
		"a druid has no inspiration":    {"druid", 5, func(f *FeatureFixture) { f.InspirationSpent = 1 }},
		"a bard has no Second Wind":     {"bard", 5, func(f *FeatureFixture) { f.SecondWindSpent = 1 }},
	} {
		f := resourceBuild(t, c.class, c.level, 16)
		c.set(f.build.Features)
		if _, err := f.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
	// The same ledgers inside the table project.
	f := resourceBuild(t, "bard", 3, 16)
	f.build.Features.SlotsSpent, f.build.Features.InspirationSpent = []int{4, 2}, 3
	if got := resourceMap(f.sheet()); got["spell-slot-1"] != "0/4" || got["spell-slot-2"] != "0/2" || got[FeatureBardicInspiration] != "0/3" {
		t.Errorf("spent: %v", got)
	}
}

func TestClassFixtureNeedsItsEntitlementAndLevel(t *testing.T) {
	for _, class := range []string{"fighter", "bard", "cleric", "druid", "wizard", "sorcerer"} {
		for reason, mutate := range map[string]func(*featureBuild){
			"not entitled":     func(f *featureBuild) { f.build.Features.Entitled = false },
			"other profile":    func(f *featureBuild) { f.build.Features.Profile = "imported" },
			"level zero":       func(f *featureBuild) { f.level = 0 },
			"level twenty-one": func(f *featureBuild) { f.level = 21 },
			"forged HP":        func(f *featureBuild) { f.hp++ },
			"casting":          func(f *featureBuild) { f.build.Casting = &CastingBuild{} },
			"armored":          func(f *featureBuild) { f.build.Armor = "chain-mail" },
			"legacy surge":     func(f *featureBuild) { f.build.ActionSurgeSpent = true },
			"legacy wind":      func(f *featureBuild) { f.build.SecondWind = 1 },
			"too little XP":    func(f *featureBuild) { f.xp = clericLevelXP[f.level] - 1 },
			"extra hit dice":   func(f *featureBuild) { f.build.HitDice++ },
		} {
			f := resourceBuild(t, class, 5, 16)
			mutate(f)
			if _, err := f.project(); err == nil {
				t.Errorf("%s %s projected", class, reason)
			}
		}
	}
}

func spend(f *FeatureFixture) {
	f.SecondWindSpent, f.ActionSurgeSpent, f.IndomitableSpent = 3, 2, 3
}

func TestFighterRestRecovery(t *testing.T) {
	// Short Rest: one Second Wind, all Action Surge, no Indomitable.
	f := resourceBuild(t, "fighter", 17, 10)
	spend(f.build.Features)
	sheet, err := Project(f.stats(nil), f.level, 10, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Lifecycle(&f.build, sheet, ShortRest, "", "short", 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.build.Features; got.SecondWindSpent != 2 || got.ActionSurgeSpent != 0 || got.IndomitableSpent != 3 {
		t.Fatalf("short rest ledger %+v", got)
	}
	want := []ResourceChange{{"second-wind", "Second Wind", 1, 2}, {"action-surge", "Action Surge", 0, 2}}
	if !slices.Equal(r.Recovered, want) || r.Recharge.Event != RestCompleted {
		t.Fatalf("short rest %+v", r)
	}
	// Long Rest: everything, including Indomitable.
	sheet, err = Project(f.stats(nil), f.level, 10, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	r, err = Lifecycle(&f.build, sheet, LongRest, "", "long", 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.build.Features; got.SecondWindSpent != 0 || got.ActionSurgeSpent != 0 || got.IndomitableSpent != 0 {
		t.Fatalf("long rest ledger %+v", got)
	}
	want = []ResourceChange{{"second-wind", "Second Wind", 2, 4}, {"indomitable", "Indomitable", 0, 3}}
	if !slices.Equal(r.Recovered, want) || r.Recharge.Event != LongRestCompleted {
		t.Fatalf("long rest %+v", r)
	}
	if !slices.Contains(r.SourceIDs, indomitableSource) || !slices.Contains(r.SourceIDs, secondWindSource) {
		t.Fatalf("sources %v", r.SourceIDs)
	}
}

func TestBardRestRecovery(t *testing.T) {
	// Before level 5 a Short Rest recovers neither Inspiration nor a slot.
	f := resourceBuild(t, "bard", 4, 16)
	f.build.Features.InspirationSpent, f.build.Features.SlotsSpent = 3, []int{4, 3}
	sheet, err := Project(f.stats(nil), f.level, 10, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	r, err := FeatureShortRest(&f.build, sheet, "", "short", 0, nil)
	if err != nil || len(r.Recovered) != 0 || f.build.Features.InspirationSpent != 3 || !slices.Equal(f.build.Features.SlotsSpent, []int{4, 3}) {
		t.Fatalf("short rest %+v %v ledger %+v", r, err, f.build.Features)
	}
	// An interrupted Long Rest stopped after an hour is a Short Rest.
	if r, err = FeatureLongRest(&f.build, sheet, "stopped-after-2", "stopped", 0); err != nil || len(r.Recovered) != 0 || r.Recharge.Event != RestCompleted {
		t.Fatalf("stopped %+v %v", r, err)
	}
	r, err = FeatureLongRest(&f.build, sheet, "", "long", 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []ResourceChange{{FeatureBardicInspiration, "Bardic Inspiration (d6)", 0, 3}, {"spell-slot-1", "Level 1 spell slots", 0, 4}, {"spell-slot-2", "Level 2 spell slots", 0, 3}}
	if !slices.Equal(r.Recovered, want) || f.build.Features.InspirationSpent != 0 || f.build.Features.SlotsSpent != nil {
		t.Fatalf("long rest %+v ledger %+v", r.Recovered, f.build.Features)
	}
	// From level 5 (Font of Inspiration) a Short Rest recovers every use, and
	// still no slot.
	f = resourceBuild(t, "bard", 5, 16)
	f.build.Features.InspirationSpent, f.build.Features.SlotsSpent = 2, []int{1, 1, 1}
	sheet, err = Project(f.stats(nil), f.level, 10, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	r, err = FeatureShortRest(&f.build, sheet, "", "short", 0, nil)
	if err != nil || len(r.Recovered) != 1 || r.Recovered[0] != (ResourceChange{FeatureBardicInspiration, "Bardic Inspiration (d8)", 1, 3}) || !slices.Equal(f.build.Features.SlotsSpent, []int{1, 1, 1}) {
		t.Fatalf("level 5 short rest %+v %v ledger %+v", r, err, f.build.Features)
	}
}

func TestClericRestRecoversSlotsOnlyOnALongRest(t *testing.T) {
	f := resourceBuild(t, "cleric", 20, 10)
	f.build.Features.SlotsSpent = []int{4, 3, 3, 3, 3, 2, 2, 1, 1}
	sheet, err := Project(f.stats(nil), f.level, 10, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := FeatureShortRest(&f.build, sheet, "", "short", 0, nil); err != nil || len(r.Recovered) != 0 {
		t.Fatalf("short rest %+v %v", r, err)
	}
	r, err := FeatureLongRest(&f.build, sheet, "", "long", 0)
	if err != nil || len(r.Recovered) != 9 || f.build.Features.SlotsSpent != nil {
		t.Fatalf("long rest %+v %v", r, err)
	}
	for i, change := range r.Recovered {
		if want := fullCasterRows[19][i]; change.Before != 0 || change.After != want || change.ID != fmt.Sprintf("spell-slot-%d", i+1) {
			t.Errorf("slot %d: %+v", i+1, change)
		}
	}
	// Recovered slots are full again, so a second recovery changes nothing.
	if again := RecoverClassResources(&f.build, sheet, r.Recharge); len(again) != 0 {
		t.Fatalf("recovered twice: %+v", again)
	}
}

func TestDruidRestRecovery(t *testing.T) {
	f := resourceBuild(t, "druid", 17, 10)
	f.build.Features.WildShapeSpent = 4
	sheet, err := Project(f.stats(nil), f.level, 10, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []ResourceChange{{FeatureWildShape, "Wild Shape", 0, 1}, {FeatureWildShape, "Wild Shape", 1, 2}} {
		r, err := FeatureShortRest(&f.build, sheet, "", "short", 0, nil)
		if err != nil || len(r.Recovered) != 1 || r.Recovered[0] != want {
			t.Fatalf("short rest %+v %v", r, err)
		}
		if sheet, err = Project(f.stats(nil), f.level, 10, f.hp, f.xp); err != nil {
			t.Fatal(err)
		}
	}
	r, err := FeatureLongRest(&f.build, sheet, "", "long", 0)
	if err != nil || len(r.Recovered) != 1 || r.Recovered[0] != (ResourceChange{FeatureWildShape, "Wild Shape", 2, 4}) || f.build.Features.WildShapeSpent != 0 {
		t.Fatalf("long rest %+v %v", r, err)
	}
	// Already full: nothing to recover, and the change list stays empty.
	if r, err = FeatureShortRest(&f.build, sheet, "", "again", 0, nil); err != nil || len(r.Recovered) != 0 {
		t.Fatalf("full %+v %v", r, err)
	}
}

func TestClassResourcesRecoverOnlyFromCompletedRestEvents(t *testing.T) {
	f := resourceBuild(t, "fighter", 17, 10)
	spend(f.build.Features)
	sheet := f.sheet()
	for _, event := range []*RechargeEvent{nil, {Event: "rest-interrupted"}, {Event: "rest-previewed"}, {}} {
		if got := RecoverClassResources(&f.build, sheet, event); got != nil {
			t.Errorf("event %+v recovered %+v", event, got)
		}
	}
	if got := f.build.Features; got.SecondWindSpent != 3 || got.ActionSurgeSpent != 2 || got.IndomitableSpent != 3 {
		t.Fatalf("ledger changed: %+v", got)
	}
	// A build with no entitlement or sheet recovers nothing.
	if RecoverClassResources(nil, sheet, &RechargeEvent{Event: LongRestCompleted}) != nil || RecoverClassResources(&Build{Class: "fighter"}, sheet, &RechargeEvent{Event: LongRestCompleted}) != nil || RecoverClassResources(&f.build, nil, &RechargeEvent{Event: LongRestCompleted}) != nil {
		t.Fatal("recovered without a fixture")
	}
}

func TestClassResourceLedgerSurvivesJSON(t *testing.T) {
	f := resourceBuild(t, "bard", 9, 16)
	f.build.Features.SlotsSpent, f.build.Features.InspirationSpent = []int{1, 0, 2}, 1
	raw, err := json.Marshal(f.build.Features)
	if err != nil {
		t.Fatal(err)
	}
	var back FeatureFixture
	if err := json.Unmarshal(raw, &back); err != nil || !slices.Equal(back.SlotsSpent, []int{1, 0, 2}) || back.InspirationSpent != 1 {
		t.Fatalf("%s %+v %v", raw, back, err)
	}
	// An unspent character saves no ledger fields.
	raw, _ = json.Marshal(resourceBuild(t, "bard", 9, 16).build.Features)
	if string(raw) != `{"profile":"class-features-isolated-v1","isolated_entitlement":true,"armor_class":14}` {
		t.Fatalf("%s", raw)
	}
}
