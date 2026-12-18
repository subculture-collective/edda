package srd521

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// #593: a Cleric's level 1 is row 1 of the Cleric table (PDF p. 36). Level 1
// has Spellcasting, three cantrips, four prepared spells, two level 1 slots,
// Proficiency Bonus +2 from the character-level table, the earned XP the next
// level needs, and neither Channel Divinity (level 2) nor a Life Domain
// feature (the subclass is level 3). Each feature is listed once.
func TestClericLevelOneIsRowOneOfTheTable(t *testing.T) {
	g := resourceBuild(t, "cleric", 1, 10)
	sheet := g.sheet()
	if sheet.Proficiency.Value != 2 || sheet.Progression.CurrentXP != 0 || sheet.Progression.LevelXP != 0 || sheet.Progression.NextLevelXP != 300 {
		t.Fatalf("progression: %+v %+v", sheet.Proficiency, sheet.Progression)
	}
	if got := slotsOf(sheet); !slices.Equal(got, []int{2}) {
		t.Fatalf("slots: %v", got)
	}
	if ClericCantrips(1) != 3 || ClericPreparedCount(1) != 4 {
		t.Fatalf("columns: %d cantrips, %d prepared", ClericCantrips(1), ClericPreparedCount(1))
	}
	if resourceMax(sheet, FeatureChannelDivinity) != 0 || HasFeature(sheet, FeatureChannelDivinity) {
		t.Fatalf("a level 1 Cleric has no Channel Divinity: %+v", sheet.Resources)
	}
	seen := map[string]int{}
	for _, c := range sheet.Capabilities {
		seen[c.ID]++
		if strings.Contains(c.ID, "life") || strings.Contains(c.ID, "disciple") || c.ID == LifeDomain {
			t.Fatalf("a level 1 Cleric has no Life Domain feature: %+v", c)
		}
	}
	if seen[FeatureClericSpellcasting] != 1 {
		t.Fatalf("Spellcasting is listed once: %v", seen)
	}
	// Row 1 is exact: the level that would be 2 is not given at level 1.
	if sheet2 := resourceBuild(t, "cleric", 2, 10).sheet(); resourceMax(sheet2, FeatureChannelDivinity) == 0 {
		t.Fatal("level 2 has Channel Divinity")
	}
}

// #613: entering the Cleric as a later class applies level 1 only: its
// Spellcasting, three cantrips, four prepared spells from its own table and the
// Divine Order row, slots from the multiclass table, one level-1 Hit Die and
// no saving throws, skills or equipment.
func TestLaterClassClericFirstLevel(t *testing.T) {
	b := multiclassBuild("cleric", ClassLevel{"druid", 2})
	before, err := projectMulticlass(b, 2, 17, clericLevelXP[2])
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := capability(before, "prepared-spells-cleric"); ok {
		t.Fatal("the Cleric's preparation appears before the entry")
	}
	earned, err := projectMulticlass(b, 2, 17, clericLevelXP[3])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Advance(&b, earned, 2, "roll", &lifecycleDice{value: 0}); err != nil {
		t.Fatal(err)
	}
	after, err := projectMulticlass(b, 3, 20, clericLevelXP[3])
	if err != nil {
		t.Fatal(err)
	}
	prepared, ok := capability(after, "prepared-spells-cleric")
	if !ok || !strings.Contains(prepared.Label, "prepares 4 spells of levels 1 to 1") || !strings.Contains(prepared.Label, "Cleric level 1") {
		t.Fatalf("preparation: %+v", prepared)
	}
	cantrips, ok := capability(after, "cantrips-cleric")
	if !ok || !strings.Contains(cantrips.Label, "knows 3 cantrips") {
		t.Fatalf("cantrips: %+v", cantrips)
	}
	if _, ok := capability(after, "divine-order-cleric"); !ok {
		t.Fatal("Divine Order is listed")
	}
	// Slots come from the multiclass table: Druid 2 and Cleric 1 make caster
	// level 3 (4 and 2); the Druid's own preparation is not the Cleric's.
	if got := slotsOf(after); !slices.Equal(got, []int{4, 2}) {
		t.Fatalf("slots: %v", got)
	}
	// Reduced traits: no saving throws, other skills, tools or equipment.
	grants, ok := capability(after, "multiclass-proficiencies-cleric")
	if !ok || !strings.Contains(grants.Label, "no saving throws, other skills, tools or starting equipment") || after.Saves["wisdom"].Value != before.Saves["wisdom"].Value {
		t.Fatalf("later-class traits: %+v", grants)
	}
	// The Cleric as the first class lists the same rows once, from its own level.
	first := multiclassBuild("druid", ClassLevel{"cleric", 3})
	sheet, err := projectMulticlass(first, 3, 24, clericLevelXP[3])
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := capability(sheet, "prepared-spells-cleric"); !strings.Contains(p.Label, "prepares 6 spells of levels 1 to 2") {
		t.Fatalf("Cleric 3 preparation: %+v", p)
	}
}

// The catalogue is an independent source of expected capacities and grants.
// It supplies no choices or runtime entitlements.
func TestClericAdvancementMatchesCatalogue(t *testing.T) {
	records := map[string]CharacterRecord{}
	for _, r := range clericCatalogue(t).Records {
		records[r.ID] = r
	}
	for level := 2; level <= 20; level++ {
		t.Run(fmt.Sprint(level), func(t *testing.T) {
			from := level - 1
			f := completeProgressionCleric(t, from)
			f.xp = clericLevelXP[level] - 1
			short := f.sheet()
			if len(short.ClericLevelChoices) != 0 {
				t.Fatal("offered choices below XP threshold")
			}
			f.xp++
			before := f.sheet()
			entry := testClericEntries(before.ClericLevelChoices)
			hp, err := BindAdvancementChoice(&f.build, from, entry)
			if level == 20 {
				if err == nil || len(before.ClericLevelChoices) > 0 {
					t.Fatal("offered level 20 without Wish")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			dice := new(hpAdapterDice)
			if _, err := Advance(&f.build, short, from, "roll", dice); err == nil || dice.calls != 0 {
				t.Fatal("rolled without earned XP")
			}
			result, err := Advance(&f.build, before, from, hp, nil)
			if err != nil {
				t.Fatal(err)
			}
			f.level, f.hp = level, result.MaxHPAfter
			after := f.sheet()
			row := records[fmt.Sprintf("%slevel/cleric/%d", clericID, level)]
			if after.Proficiency.Value != row.Progression.ProficiencyBonus || len(after.ClericLevelChoices) > 0 || !slices.Contains(result.SourceIDs, row.ID) {
				t.Fatal("missing row source, incorrect proficiency or duplicate advance")
			}
			for _, id := range row.Progression.FeatureRefs {
				if !slices.Contains(result.SourceIDs, id) {
					t.Errorf("missing source %s", id)
				}
			}
			check := func(key string, got int) {
				t.Helper()
				record, ok := records[clericID+key]
				if !ok {
					t.Fatalf("no record for %s", key)
				}
				want := 0
				for _, v := range record.ValuesByLevel {
					if v.Level == level {
						want = v.Value
					}
				}
				if got != want {
					t.Errorf("%s: got %d, want %d", key, got, want)
				}
			}
			cantrips, spells := clericHeld(f.build.Casting.SpellCohort.Spells, LifeDomainSpells(level))
			check("choice/cleric/cantrips", cantrips)
			check("choice/cleric/prepared-spells", spells)
			check("resource/cleric/channel-divinity", resourceMax(after, FeatureChannelDivinity))
			for i := 1; i <= 9; i++ {
				id := fmt.Sprintf("spell-slot-%d", i)
				check("resource/cleric/"+id, resourceMax(after, id))
			}
		})
	}
}
