package srd521

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// rangerSlotRows are the Ranger table's five slot columns at levels 1 to 20
// (PDF p. 58), restated from the source, not computed.
var rangerSlotRows = [20][5]int{
	{2, 0, 0, 0, 0}, {2, 0, 0, 0, 0}, {3, 0, 0, 0, 0}, {3, 0, 0, 0, 0}, {4, 2, 0, 0, 0},
	{4, 2, 0, 0, 0}, {4, 3, 0, 0, 0}, {4, 3, 0, 0, 0}, {4, 3, 2, 0, 0}, {4, 3, 2, 0, 0},
	{4, 3, 3, 0, 0}, {4, 3, 3, 0, 0}, {4, 3, 3, 1, 0}, {4, 3, 3, 1, 0}, {4, 3, 3, 2, 0},
	{4, 3, 3, 2, 0}, {4, 3, 3, 3, 1}, {4, 3, 3, 3, 1}, {4, 3, 3, 3, 2}, {4, 3, 3, 3, 2},
}

func rangerBuild(t *testing.T, level int) *featureBuild {
	t.Helper()
	f := resourceBuild(t, "ranger", level, 10)
	f.build.Skills = []string{"athletics", "perception", "stealth", "survival"}
	return f
}

func TestRangerFixtureProjectsEveryLevel(t *testing.T) {
	for level := 1; level <= 20; level++ {
		sheet := rangerBuild(t, level).sheet()
		if sheet.Proficiency.Value != 2+(level-1)/4 {
			t.Errorf("level %d proficiency %d", level, sheet.Proficiency.Value)
		}
		// d10 first level, fixed 6 per later level, Constitution 14 (+2) each.
		if want := 10 + 2 + (level-1)*(6+2); sheet.MaxHP.Value != want {
			t.Errorf("level %d max HP %d, want %d", level, sheet.MaxHP.Value, want)
		}
		if sheet.Saves["strength"].Value != 3+sheet.Proficiency.Value || sheet.Saves["dexterity"].Value != 2+sheet.Proficiency.Value || sheet.Saves["wisdom"].Value != 1 {
			t.Errorf("level %d saves %+v", level, sheet.Saves)
		}
		hitDice, _ := hitDiceResource(sheet)
		if hitDice != level || sheet.Resources[0].Label != "Hit Dice (d10)" {
			t.Errorf("level %d resources %+v", level, sheet.Resources)
		}
		if !IsClassFeatureFixture(sheet) || sheet.Scope != fmt.Sprintf("ranger-%d-features-isolated-fixture", level) {
			t.Errorf("level %d scope %q", level, sheet.Scope)
		}
	}
}

func TestRangerSlotCountsFollowTheTableAndRecoverOnALongRest(t *testing.T) {
	for level := 1; level <= 20; level++ {
		want := map[string]string{}
		for i, n := range rangerSlotRows[level-1] {
			if n > 0 {
				want[fmt.Sprintf("spell-slot-%d", i+1)] = fmt.Sprintf("%d/%d", n, n)
			}
		}
		// Tireless: Wisdom +1, so one use.
		if level >= TirelessLevel {
			want[FeatureTireless] = "1/1"
		}
		// Nature's Veil: Wisdom +1, so one use.
		if level >= NaturesVeilLevel {
			want[FeatureNaturesVeil] = "1/1"
		}
		if got := resourceMap(rangerBuild(t, level).sheet()); fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("level %d: %v, want %v", level, got, want)
		}
		if got := RangerSlots(level); [5]int(got[:5]) != rangerSlotRows[level-1] || got[5]+got[6]+got[7]+got[8] != 0 {
			t.Errorf("RangerSlots(%d) = %v", level, got)
		}
	}
	if RangerSlots(0) != [9]int{} || RangerSlots(21) != [9]int{} {
		t.Error("a level outside 1 to 20 has slots")
	}
	f := rangerBuild(t, 9)
	f.build.Features.SlotsSpent = []int{4, 1, 2}
	sheet := f.sheet()
	if resourceMap(sheet)["spell-slot-1"] != "0/4" || resourceMap(sheet)["spell-slot-3"] != "0/2" {
		t.Fatalf("spent slots: %v", resourceMap(sheet))
	}
	if got := RecoverClassResources(&f.build, sheet, &RechargeEvent{Event: RestCompleted}); got != nil || len(f.build.Features.SlotsSpent) != 3 {
		t.Fatalf("a Short Rest recovered %v", got)
	}
	if got := RecoverClassResources(&f.build, sheet, &RechargeEvent{Event: LongRestCompleted}); len(got) != 3 || f.build.Features.SlotsSpent != nil {
		t.Fatalf("a Long Rest recovered %v, ledger %v", got, f.build.Features.SlotsSpent)
	}
	for reason, spent := range map[string][]int{"a level 1 slot over capacity": {5}, "a level 4 slot before level 13": {0, 0, 0, 1}, "a level 6 slot": {0, 0, 0, 0, 0, 1}, "negative": {-1}} {
		g := rangerBuild(t, 9)
		g.build.Features.SlotsSpent = spent
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
}

func TestRangerExtraAttackIsTwoAttacksFromLevelFive(t *testing.T) {
	for level := 1; level <= 20; level++ {
		sheet := rangerBuild(t, level).sheet()
		want := 1
		if level >= 5 {
			want = 2
		}
		if got := sheet.AttacksPerAction(); got != want || RangerAttacks(sheet) != want {
			t.Errorf("level %d: %d attacks, want %d", level, got, want)
		}
		if HasFeature(sheet, FeatureExtraAttack) != (level >= 5) {
			t.Errorf("level %d Extra Attack %v", level, HasFeature(sheet, FeatureExtraAttack))
		}
	}
	// Another class's total is never added: a Fighter 20 makes 4, a Monk 5 makes 2.
	if got := resourceBuild(t, "fighter", 20, 10).sheet().AttacksPerAction(); got != 4 {
		t.Errorf("Fighter 20 makes %d", got)
	}
	if RangerAttacks(nil) != 1 || RangerAttacks(&CharacterSheet{}) != 1 || RangerAttacks(resourceBuild(t, "fighter", 20, 10).sheet()) != 1 {
		t.Error("a sheet that is not a Ranger fixture gets the Ranger's attacks")
	}
	forged := *rangerBuild(t, 5).sheet()
	forged.Scope = "ranger-5-forged"
	if RangerAttacks(&forged) != 1 {
		t.Error("a forged scope gets Extra Attack")
	}
}

func TestRovingAddsTenFeetAndEqualClimbAndSwimSpeeds(t *testing.T) {
	for level := 1; level <= 20; level++ {
		sheet := rangerBuild(t, level).sheet()
		if level < 6 {
			if sheet.Speed != nil || sheet.ClimbSpeed != 0 || sheet.SwimSpeed != 0 || sheet.WalkingSpeed() != 0 {
				t.Errorf("level %d has Roving: %+v", level, sheet.Speed)
			}
			continue
		}
		if sheet.WalkingSpeed() != 40 || sheet.ClimbSpeed != 40 || sheet.SwimSpeed != 40 || len(sheet.Speed.Derivation) != 2 {
			t.Errorf("level %d: Speed %+v climb %d swim %d", level, sheet.Speed, sheet.ClimbSpeed, sheet.SwimSpeed)
		}
		// +10 once, however high the level.
		if sheet.Speed.Derivation[1].Value != RovingFeet || sheet.Speed.Derivation[1].SourceID != rovingSource {
			t.Errorf("level %d terms %+v", level, sheet.Speed.Derivation)
		}
	}
	// At 0 Hit Points the creature is Unconscious: Speed 0, and so Climb and Swim.
	f := rangerBuild(t, 6)
	if sheet, err := Project(f.stats(nil), f.level, 0, f.hp, f.xp); err != nil || sheet.WalkingSpeed() != 0 || sheet.ClimbSpeed != 0 || sheet.SwimSpeed != 0 {
		t.Errorf("an Unconscious Ranger: %v %+v", err, sheet)
	}
	// Heavy armor withholds the bonus. The fixture allows none, so the helper
	// is the proof, and a fixture in armor stays refused.
	heavy := rangerSpeed(nil, 10, 20)
	if heavy.Value != 40 {
		t.Errorf("rangerSpeed %+v", heavy)
	}
	g := rangerBuild(t, 6)
	g.build.Armor = "chain-mail"
	if _, err := g.project(); err == nil {
		t.Error("a Ranger fixture in chain mail projected")
	}
	// Other classes get no Speed or Roving from the fixture.
	if sheet := resourceBuild(t, "fighter", 10, 10).sheet(); sheet.Speed != nil || sheet.ClimbSpeed != 0 {
		t.Errorf("Fighter Speed %+v", sheet.Speed)
	}
}

func TestRangerExpertiseCountsAndChoices(t *testing.T) {
	for level, ok := range map[int][]int{1: {0}, 2: {0, 1}, 8: {0, 1}, 9: {0, 1, 3}, 20: {0, 1, 3}} {
		for count := 0; count <= 4; count++ {
			f := rangerBuild(t, level)
			f.build.Expertise = f.build.Skills[:count]
			_, err := f.project()
			if (err == nil) != slices.Contains(ok, count) {
				t.Errorf("level %d with %d Expertise skills: %v", level, count, err)
			}
		}
	}
	f := rangerBuild(t, 9)
	f.build.Expertise = []string{"stealth"}
	if err := ChooseRangerExpertise(&f.build, 9, []string{"perception", "survival"}); err != nil || !slices.Equal(f.build.Expertise, []string{"stealth", "perception", "survival"}) {
		t.Fatalf("%v %v", err, f.build.Expertise)
	}
	sheet := f.sheet()
	for _, skill := range []string{"stealth", "perception", "survival"} {
		if got := sheet.Skills[skill].Value; got < 2*sheet.Proficiency.Value {
			t.Errorf("%s %d without double proficiency", skill, got)
		}
	}
	if sheet.Skills["athletics"].Value >= 2*sheet.Proficiency.Value {
		t.Error("a skill without Expertise doubled")
	}
	// Expertise is taken once.
	if err := ChooseRangerExpertise(&f.build, 9, []string{"athletics", "insight"}); err == nil {
		t.Error("Expertise taken twice")
	}
}

func TestDeftExplorerAndExpertiseRejectInvalidSkills(t *testing.T) {
	f := rangerBuild(t, 2)
	if err := ChooseDeftExplorerExpertise(&f.build, 2, "arcana"); err == nil {
		t.Error("Deft Explorer doubled a skill the Ranger lacks")
	}
	if err := ChooseDeftExplorerExpertise(&f.build, 1, "stealth"); err == nil {
		t.Error("Deft Explorer at Ranger level 1")
	}
	if err := ChooseDeftExplorerExpertise(&f.build, 2, "stealth"); err != nil || !slices.Equal(f.build.Expertise, []string{"stealth"}) {
		t.Fatalf("%v %v", err, f.build.Expertise)
	}
	if err := ChooseDeftExplorerExpertise(&f.build, 2, "survival"); err == nil || len(f.build.Expertise) != 1 {
		t.Error("Deft Explorer chosen twice")
	}
	if err := ChooseRangerExpertise(&f.build, 2, []string{"perception", "survival"}); err == nil {
		t.Error("Expertise at Ranger level 2")
	}
	g := rangerBuild(t, 9)
	for reason, c := range map[string]struct {
		have   []string
		skills []string
	}{
		"before Deft Explorer's choice":   {nil, []string{"perception", "survival"}},
		"a repeated skill":                {[]string{"stealth"}, []string{"perception", "perception"}},
		"a skill that already has it":     {[]string{"stealth"}, []string{"stealth", "perception"}},
		"an unproficient skill":           {[]string{"stealth"}, []string{"perception", "arcana"}},
		"one skill":                       {[]string{"stealth"}, []string{"perception"}},
		"three skills":                    {[]string{"stealth"}, []string{"perception", "survival", "athletics"}},
		"an inferred empty string":        {[]string{"stealth"}, []string{"", "perception"}},
		"already holding Expertise (3)":   {[]string{"stealth", "perception", "survival"}, []string{"athletics", "athletics"}},
		"already holding Expertise (3) b": {[]string{"stealth", "perception", "survival"}, []string{"athletics", "insight"}},
	} {
		g.build.Expertise = slices.Clone(c.have)
		if err := ChooseRangerExpertise(&g.build, 9, c.skills); err == nil || !slices.Equal(g.build.Expertise, c.have) {
			t.Errorf("%s: %v, Expertise %v", reason, err, g.build.Expertise)
		}
	}
	// Another class has neither feature.
	w := resourceBuild(t, "fighter", 9, 10)
	if ChooseDeftExplorerExpertise(&w.build, 9, "athletics") == nil || ChooseRangerExpertise(&w.build, 9, []string{"athletics", "history"}) == nil || ChooseDeftExplorerExpertise(nil, 2, "athletics") == nil {
		t.Error("a non-Ranger chose Ranger Expertise")
	}
}

func TestRangerCapabilitiesFollowTheClassLevel(t *testing.T) {
	for level, want := range map[int][]string{
		1: {FeatureRangerSpellcasting}, 2: {FeatureRangerSpellcasting, FeatureDeftExplorer}, 5: {FeatureExtraAttack},
		6: {FeatureRoving}, 9: {FeatureRangerExpertise}, 20: {FeatureRangerSpellcasting, FeatureDeftExplorer, FeatureExtraAttack, FeatureRoving, FeatureRangerExpertise},
	} {
		ids := capabilityIDs(rangerBuild(t, level).sheet())
		for _, id := range want {
			if !slices.Contains(ids, id) {
				t.Errorf("level %d lacks %s: %v", level, id, ids)
			}
		}
	}
	for level, absent := range map[int][]string{1: {FeatureDeftExplorer, FeatureExtraAttack}, 4: {FeatureExtraAttack}, 5: {FeatureRoving}, 8: {FeatureRangerExpertise}} {
		ids := capabilityIDs(rangerBuild(t, level).sheet())
		for _, id := range absent {
			if slices.Contains(ids, id) {
				t.Errorf("level %d has %s", level, id)
			}
		}
	}
}

func TestHunterIdentityNeedsTheChosenSubclassAndOwnRangerLevel(t *testing.T) {
	for level := 1; level <= 20; level++ {
		f := rangerBuild(t, level)
		f.build.Features.Subclass = Hunter
		sheet, err := f.project()
		if level < subclassLevel {
			if err == nil {
				t.Errorf("a Hunter at Ranger level %d projected", level)
			}
			continue
		}
		if err != nil {
			t.Fatalf("level %d: %v", level, err)
		}
		ids := capabilityIDs(sheet)
		for _, feature := range []struct {
			id    string
			level int
		}{{"hunters-lore", 3}, {"hunters-prey", 3}, {"defensive-tactics", 7}, {"superior-hunters-prey", 11}, {"superior-hunters-defense", 15}} {
			if slices.Contains(ids, feature.id) != (level >= feature.level) {
				t.Errorf("level %d feature %s: %v", level, feature.id, ids)
			}
		}
		if !slices.Contains(ids, Hunter) {
			t.Errorf("level %d lacks the Hunter: %v", level, ids)
		}
	}
	// No chosen subclass grants nothing, however high the level.
	if ids := capabilityIDs(rangerBuild(t, 20).sheet()); slices.Contains(ids, Hunter) || slices.Contains(ids, "hunters-lore") {
		t.Errorf("an unchosen Hunter: %v", ids)
	}
	for reason, c := range map[string]struct {
		class, subclass string
		level           int
	}{
		"a Fighter Hunter":      {"fighter", Hunter, 5},
		"a Wizard Hunter":       {"wizard", Hunter, 5},
		"a Ranger Evoker":       {"ranger", Evoker, 5},
		"a Ranger Berserker":    {"ranger", Berserker, 5},
		"an unknown Ranger way": {"ranger", "beast-master", 5},
	} {
		f := resourceBuild(t, c.class, c.level, 10)
		f.build.Features.Subclass = c.subclass
		if _, err := f.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
	// The predicate runs on the class standing alone.
	for _, c := range []struct {
		standing ClassStanding
		subclass string
		want     bool
	}{
		{ClassStanding{"ranger", 3}, Hunter, true}, {ClassStanding{"ranger", 2}, Hunter, false}, {ClassStanding{"ranger", 20}, Hunter, true},
		{ClassStanding{"ranger", 20}, "", false}, {ClassStanding{"fighter", 20}, Hunter, false}, {ClassStanding{"ranger", 20}, "evoker", false},
	} {
		if got, err := HunterIdentity(c.standing, c.subclass); err != nil || got != c.want {
			t.Errorf("%+v %q: %v %v", c.standing, c.subclass, got, err)
		}
	}
	if _, err := HunterIdentity(ClassStanding{"ranger", 21}, Hunter); err == nil {
		t.Error("level 21 accepted")
	}
	if _, err := HunterIdentity(ClassStanding{"ranger", 0}, Hunter); err == nil {
		t.Error("level 0 accepted")
	}
}

func TestRangerFixtureRefusesForgedBuilds(t *testing.T) {
	for reason, edit := range map[string]func(*Build){
		"no entitlement":       func(b *Build) { b.Features.Entitled = false },
		"another profile":      func(b *Build) { b.Features.Profile = "class-features-v2" },
		"a Sorcerer field":     func(b *Build) { b.Features.SorceryPointsSpent = 1 },
		"a Wizard spellbook":   func(b *Build) { b.Features.Spellbook = wizardBook(5) },
		"a Rage use":           func(b *Build) { b.Features.RageSpent = 1 },
		"armor":                func(b *Build) { b.Armor = "chain-mail" },
		"a shield":             func(b *Build) { b.Shield = true },
		"a fighting style":     func(b *Build) { b.FightingStyle = "archery" },
		"casting":              func(b *Build) { b.Casting = &CastingBuild{} },
		"Hit Dice over level":  func(b *Build) { b.HitDice = 6 },
		"an Action Surge use":  func(b *Build) { b.Features.ActionSurgeSpent = 1 },
		"a Bardic Inspiration": func(b *Build) { b.Features.InspirationSpent = 1 },
	} {
		f := rangerBuild(t, 5)
		edit(&f.build)
		if _, err := f.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
	f := rangerBuild(t, 5)
	f.hp++
	if _, err := f.project(); err == nil {
		t.Error("forged maximum HP projected")
	}
}

func TestRangerSpellListIsTheFortyEightPrintedEntries(t *testing.T) {
	list := RangerSpellList()
	if len(list) != 48 {
		t.Fatalf("%d entries", len(list))
	}
	perLevel := map[int]int{}
	for _, s := range list {
		perLevel[s.Level]++
	}
	if fmt.Sprint(perLevel) != "map[1:13 2:15 3:12 4:5 5:3]" {
		t.Fatalf("per level %v", perLevel)
	}
	for id, want := range map[string]struct {
		level                 int
		ritual, concentration bool
	}{
		"hunters-mark": {1, false, true}, "alarm": {1, true, false}, "silence": {2, true, true}, "revivify": {3, false, false},
		"conjure-woodland-beings": {4, false, true}, "commune-with-nature": {5, true, false}, "tree-stride": {5, false, true},
	} {
		s, ok := RangerListSpell(id)
		if !ok || s.Level != want.level || s.Ritual != want.ritual || s.Concentration != want.concentration {
			t.Errorf("%s: %+v %v", id, s, ok)
		}
	}
	for _, id := range []string{"fireball", "acid-splash", "guidance", "wish", "", "Hunters-Mark", "hail-of-thorns"} {
		if _, ok := RangerListSpell(id); ok {
			t.Errorf("%q is on the Ranger list", id)
		}
	}
	// The list matches the catalogue's printed class lists: a spell naming the
	// Ranger is a member, and no other spell is.
	checked := 0
	for _, s := range loadAllSpellLists(t) {
		_, member := RangerListSpell(s.id)
		if member != slices.Contains(s.lists, "ranger") {
			t.Errorf("%s: member %v, lists %v", s.id, member, s.lists)
		}
		if member {
			got, _ := RangerListSpell(s.id)
			if got.Level != s.level || got.Page != s.page {
				t.Errorf("%s: %+v differs from catalogue level %d page %d", s.id, got, s.level, s.page)
			}
			checked++
		}
	}
	if checked != 48 {
		t.Errorf("checked %d members against the catalogue", checked)
	}
	// A returned list is a copy.
	list[0].ID = "changed"
	if RangerSpellList()[0].ID == "changed" {
		t.Error("the list aliases its table")
	}
}

func TestDruidicWarriorCantripsAreTheElevenDruidCantrips(t *testing.T) {
	cantrips := DruidicWarriorCantrips()
	if len(cantrips) != 11 {
		t.Fatalf("%d cantrips", len(cantrips))
	}
	for _, s := range cantrips {
		if s.Level != 0 {
			t.Errorf("%s has level %d", s.ID, s.Level)
		}
		if RangerSpellAccess(s.ID, false) == nil {
			t.Errorf("%s is a Ranger spell without Druidic Warrior", s.ID)
		}
		if err := RangerSpellAccess(s.ID, true); err != nil {
			t.Errorf("%s: %v", s.ID, err)
		}
	}
	for _, c := range []struct {
		id        string
		warrior   bool
		allowed   bool
		reasoning string
	}{
		{"hunters-mark", false, true, "a Ranger spell"}, {"hunters-mark", true, true, "a Ranger spell"},
		{"fireball", true, false, "a Wizard spell"}, {"sacred-flame", true, false, "a Cleric cantrip"},
		{"druidcraft", false, false, "a Druid cantrip without the style"}, {"wild-shape", true, false, "not a spell"},
		{"", true, false, "empty"},
	} {
		if err := RangerSpellAccess(c.id, c.warrior); (err == nil) != c.allowed {
			t.Errorf("%s (%s) with Druidic Warrior %v: %v", c.id, c.reasoning, c.warrior, err)
		}
	}
}

func TestMulticlassSlotsUseTheRangerHalfLevelAndTheCombinedTable(t *testing.T) {
	for _, c := range []struct {
		levels []ClassLevel
		want   [9]int
	}{
		// A single Spellcasting class uses its own table.
		{[]ClassLevel{{"ranger", 1}}, [9]int{2}},
		{[]ClassLevel{{"ranger", 5}}, [9]int{4, 2}},
		{[]ClassLevel{{"ranger", 20}}, [9]int{4, 3, 3, 3, 2}},
		{[]ClassLevel{{"fighter", 4}, {"ranger", 5}}, [9]int{4, 2}},
		{[]ClassLevel{{"ranger", 5}, {"barbarian", 3}}, [9]int{4, 2}},
		// Two Spellcasting classes combine: Ranger 5 counts 3, Wizard 3 counts 3, so
		// caster level 6 gives 4/3/3.
		{[]ClassLevel{{"ranger", 5}, {"wizard", 3}}, [9]int{4, 3, 3}},
		// Ranger 1 counts 1 (rounded up), Cleric 1 counts 1: caster level 2.
		{[]ClassLevel{{"ranger", 1}, {"cleric", 1}}, [9]int{3}},
		{[]ClassLevel{{"ranger", 2}, {"cleric", 1}}, [9]int{3}},
		{[]ClassLevel{{"ranger", 3}, {"cleric", 1}}, [9]int{4, 2}},
		{[]ClassLevel{{"ranger", 10}, {"wizard", 10}}, [9]int{4, 3, 3, 3, 2, 1, 1, 1}},
		// Rounding up is per class, not on the sum: Ranger 3 and Paladin 3 count 2
		// and 2, caster level 4, not 3.
		{[]ClassLevel{{"ranger", 3}, {"paladin", 3}}, [9]int{4, 3}},
		// A Warlock adds nothing.
		{[]ClassLevel{{"ranger", 5}, {"warlock", 5}}, [9]int{4, 2}},
	} {
		got, err := MulticlassSpellSlots(c.levels)
		if err != nil || got != c.want {
			t.Errorf("%v: %v %v, want %v", c.levels, got, err, c.want)
		}
	}
	// Preparation stays on the class's own table, never the combined slots.
	for _, c := range []struct {
		level, count, highest int
	}{{1, 2, 1}, {5, 6, 2}, {9, 9, 3}, {13, 11, 4}, {17, 14, 5}, {20, 15, 5}} {
		if count, highest, err := MulticlassPreparation("ranger", c.level); err != nil || count != c.count || highest != c.highest {
			t.Errorf("Ranger %d prepares %d to level %d (%v), want %d to %d", c.level, count, highest, err, c.count, c.highest)
		}
	}
	for _, bad := range [][]ClassLevel{{{"ranger", 0}}, {{"ranger", 21}}, {{"ranger", 5}, {"unknown", 1}}, {{"ranger", 20}, {"wizard", 20}}} {
		if got, err := MulticlassSpellSlots(bad); err == nil {
			t.Errorf("%v accepted: %v", bad, got)
		}
	}
}

func TestRangerFirstCharacterCoreProficienciesAndThreeSkills(t *testing.T) {
	origin := ClassOrigin{Class: "ranger", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"perception", "stealth", "survival"}}
	p, err := PreviewClassOrigin(origin)
	if err != nil {
		t.Fatal(err)
	}
	if p.HitDie != 10 {
		t.Errorf("Hit Die %d", p.HitDie)
	}
	want := []Proficiency{
		{"save", "strength", SkillFromClass, prefix + "ranger/core-traits"}, {"save", "dexterity", SkillFromClass, prefix + "ranger/core-traits"},
		{"weapon", "simple", SkillFromClass, prefix + "ranger/core-traits"}, {"weapon", "martial", SkillFromClass, prefix + "ranger/core-traits"},
		{"armor", "light", SkillFromClass, prefix + "ranger/core-traits"}, {"armor", "medium", SkillFromClass, prefix + "ranger/core-traits"}, {"armor", "shields", SkillFromClass, prefix + "ranger/core-traits"},
	}
	if !slices.Equal(p.Proficiencies, want) {
		t.Errorf("proficiencies %+v", p.Proficiencies)
	}
	var fromClass []string
	for _, s := range p.Skills {
		if s.Source == SkillFromClass {
			fromClass = append(fromClass, s.Skill)
			if s.SourceID != prefix+"ranger/core-traits" {
				t.Errorf("%+v", s)
			}
		}
	}
	if !slices.Equal(fromClass, []string{"perception", "stealth", "survival"}) || p.Tool != "" {
		t.Errorf("class skills %v tool %q", fromClass, p.Tool)
	}
	// Every Ranger class skill is offered. A Sage's skills and the Human's
	// Skillful skill leave all eight free.
	skills := []string{"animal-handling", "athletics", "insight", "investigation", "nature", "perception", "stealth", "survival"}
	for i, skill := range skills {
		o := ClassOrigin{Class: "ranger", Species: "human", Background: "sage", SpeciesSkill: "sleight-of-hand", ClassSkills: []string{skill, skills[(i+1)%8], skills[(i+2)%8]}}
		if _, err := PreviewClassOrigin(o); err != nil {
			t.Errorf("%s: %v", skill, err)
		}
	}
	for reason, edit := range map[string]func(*ClassOrigin){
		"two skills":                  func(o *ClassOrigin) { o.ClassSkills = []string{"perception", "stealth"} },
		"four skills":                 func(o *ClassOrigin) { o.ClassSkills = []string{"perception", "stealth", "survival", "nature"} },
		"a repeated skill":            func(o *ClassOrigin) { o.ClassSkills = []string{"perception", "perception", "survival"} },
		"a skill off the list":        func(o *ClassOrigin) { o.ClassSkills = []string{"perception", "stealth", "arcana"} },
		"a skill the background gave": func(o *ClassOrigin) { o.ClassSkills = []string{"athletics", "stealth", "survival"} },
		"a skill the species gave":    func(o *ClassOrigin) { o.ClassSkills = []string{"insight", "stealth", "survival"} },
		"a tool":                      func(o *ClassOrigin) { o.Tool = "flute" },
		"an order":                    func(o *ClassOrigin) { o.Order = "warden" },
	} {
		o := origin
		edit(&o)
		if p, err := PreviewClassOrigin(o); err == nil {
			t.Errorf("%s accepted: %+v", reason, p.Skills)
		}
	}
	// The classes with two skills still choose two.
	if _, err := PreviewClassOrigin(ClassOrigin{Class: "fighter", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"acrobatics", "history", "survival"}}); err == nil {
		t.Error("a Fighter chose three skills")
	}
}

type listedSpell struct {
	id          string
	level, page int
	lists       []string
}

// loadAllSpellLists reads every cohort's catalogue records, once per spell.
func loadAllSpellLists(t *testing.T) []listedSpell {
	t.Helper()
	files, err := filepath.Glob("testdata/spell*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("spell catalogues: %v %v", files, err)
	}
	seen := map[string]bool{}
	var out []listedSpell
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Records []struct {
				ID    string   `json:"id"`
				Level int      `json:"level"`
				Page  int      `json:"source_page"`
				Lists []string `json:"lists"`
			} `json:"records"`
		}
		if json.Unmarshal(raw, &doc) != nil {
			continue
		}
		for _, r := range doc.Records {
			id := strings.TrimPrefix(r.ID, "srd-5.2.1:content/spells/")
			if len(r.Lists) == 0 || seen[id] || id == r.ID {
				continue
			}
			seen[id] = true
			out = append(out, listedSpell{id, r.Level, r.Page, r.Lists})
		}
	}
	return out
}
