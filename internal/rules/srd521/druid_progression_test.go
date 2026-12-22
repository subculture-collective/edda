package srd521

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// druidFirstLevel is a casting Druid with a complete level 1 row.
func druidFirstLevel(t *testing.T) *featureBuild {
	t.Helper()
	f := druidCaster(resourceBuild(t, "druid", 1, 10), "guidance", PoisonSpraySpell, CureWoundsSpell, DetectMagicID, "entangle", "faerie-fire")
	f.build.Abilities["wisdom"] = 16
	return f
}

// druidStepEntry takes the first offered options of every choice the next
// level requires.
func druidStepEntry(choices []CasterLevelChoice) string {
	entry := "fixed"
	for _, g := range choices {
		if g.Replace != nil {
			continue
		}
		for _, id := range g.Options[:g.Count] {
			entry += "+" + g.Verb + "/" + id
		}
	}
	return entry
}

func druidRecords(t *testing.T) map[string]CharacterRecord {
	t.Helper()
	raw, err := os.ReadFile("testdata/character-druid.json")
	if err != nil {
		t.Fatal(err)
	}
	c, err := DecodeCharacterCatalogue(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	records := map[string]CharacterRecord{}
	for _, r := range c.Records {
		records[r.ID] = r
	}
	return records
}

// druidAt walks the casting Druid to level through the shared advancement.
// Each fixture takes one step, so the walk drops the saved step each time.
func druidAt(t *testing.T, level int, check func(f *featureBuild, before *CharacterSheet, entry string, level int)) *featureBuild {
	t.Helper()
	f := druidFirstLevel(t)
	for next := 2; next <= level; next++ {
		f.xp = clericLevelXP[next]
		before := f.sheet()
		entry := druidStepEntry(before.DruidLevelChoices)
		if check != nil {
			check(f, before, entry, next)
		}
		hp, err := BindAdvancementChoice(&f.build, next-1, entry)
		if err != nil {
			t.Fatalf("level %d %s: %v", next, entry, err)
		}
		r, err := Advance(&f.build, before, next-1, hp, nil)
		if err != nil {
			t.Fatalf("level %d: %v", next, err)
		}
		f.level, f.hp, f.build.Advancement = next, r.MaxHPAfter, nil
	}
	return f
}

// #702–#720: each level applies its own row once, with its slots, capacities,
// choices and sources, only with the XP earned.
func TestDruidProgressionRows(t *testing.T) {
	records := druidRecords(t)
	f := druidFirstLevel(t)
	for level := 2; level <= 20; level++ {
		from := level - 1
		f.xp = clericLevelXP[level] - 1
		if len(f.sheet().DruidLevelChoices) != 0 {
			t.Fatalf("level %d offered before the XP", level)
		}
		unearned := f.sheet()
		f.xp = clericLevelXP[level]
		before := f.sheet()
		entry := druidStepEntry(before.DruidLevelChoices)
		raw := f.stats(nil)
		hp, err := BindAdvancementChoice(&f.build, from, entry)
		if err != nil {
			t.Fatalf("level %d %s: %v", level, entry, err)
		}
		if _, err := Advance(&f.build, unearned, from, hp, nil); err == nil || !slices.Equal(raw, f.stats(nil)) {
			t.Fatalf("level %d advanced without the XP", level)
		}
		r, err := Advance(&f.build, before, from, hp, nil)
		row := records[fmt.Sprintf("%slevel/druid/%d", subclassCatalogue, level)]
		if err != nil || r.ClassLevel != level || r.HPGain != 7 || !slices.Contains(r.SourceIDs, row.ID) || r.ClassChoices == "" {
			t.Fatalf("level %d receipt: %+v %v", level, r, err)
		}
		for _, ref := range row.Progression.FeatureRefs {
			if !strings.HasSuffix(ref, "/subclass-feature") && !slices.Contains(r.SourceIDs, ref) {
				t.Errorf("level %d missing %s", level, ref)
			}
		}
		f.level, f.hp = level, r.MaxHPAfter
		sheet := f.sheet()
		if sheet.Proficiency.Value != row.Progression.ProficiencyBonus || len(sheet.DruidLevelChoices) != 0 || f.build.HitDice != level || !completeDruidRow(&f.build, level) {
			t.Fatalf("level %d saved row", level)
		}
		uses, _ := resourceUses(sheet, FeatureWildShape)
		if uses != WildShapeUses(level) {
			t.Fatalf("level %d Wild Shape uses %d", level, uses)
		}
		for i, n := range FullCasterSlots(level) {
			if got := CastSlotsLeft(sheet, i+1); got != n {
				t.Fatalf("level %d slot %d: %d", level, i+1, got)
			}
		}
		if _, err := Advance(&f.build, sheet, level, "fixed", nil); err == nil {
			t.Fatalf("level %d advanced twice", level)
		}
		f.build.Advancement = nil
	}
	f.xp = 1 << 30
	if sheet := f.sheet(); len(sheet.DruidLevelChoices) != 0 {
		t.Fatal("offered past level 20")
	}
	if _, err := BindAdvancementChoice(&f.build, 20, "fixed"); err == nil {
		t.Fatal("advanced past level 20")
	}
	circle := f.build.Features
	if circle.Subclass != CircleOfTheLand || circle.ElementalFury == "" || !slices.Contains(circle.KnownForms, "brown-bear") {
		t.Fatalf("choices %+v", circle)
	}
}

// #702–#720: a missing, extra, ineligible or repeated choice leaves the build
// as it was, and one cantrip can be replaced.
func TestDruidProgressionRefusesAndReplaces(t *testing.T) {
	f := druidAt(t, 2, nil)
	f.xp = clericLevelXP[3]
	sheet := f.sheet()
	raw := f.stats(nil)
	good := druidStepEntry(sheet.DruidLevelChoices)
	for _, tc := range []struct{ entry, want string }{
		{"fixed", "choose 1 for Druid subclass"},
		{good + "+subclass/" + CircleOfTheLand, "too many choices"},
		{strings.Replace(good, "subclass/"+CircleOfTheLand, "subclass/circle-of-the-moon", 1), "eligible option"},
		{good + "+fury/" + ElementalFuryPotent, "only options offered"},
		{good + "+spell/meteor-swarm", ""},
		{good + "+replace-cantrip/fire-bolt/druidcraft", "eligible option"},
		{good + "+nonsense", "only options offered"},
	} {
		if _, err := BindAdvancementChoice(&f.build, 2, tc.entry); err == nil || !strings.Contains(err.Error(), tc.want) || !slices.Equal(raw, f.stats(nil)) {
			t.Errorf("%s: %v", tc.entry, err)
		}
	}
	var replace CasterLevelChoice
	for _, g := range sheet.DruidLevelChoices {
		if g.Verb == "replace-cantrip" {
			replace = g
		}
	}
	old, next := replace.Replace[0], ""
	for _, id := range replace.Options {
		if !strings.Contains(good, "cantrip/"+id) {
			next = id
		}
	}
	entry := good + "+replace-cantrip/" + old + "/" + next
	hp, err := BindAdvancementChoice(&f.build, 2, entry)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Advance(&f.build, sheet, 2, hp, nil); err != nil {
		t.Fatal(err)
	}
	if spells := f.build.Casting.SpellCohort.Spells; slices.Contains(spells, old) || !slices.Contains(spells, next) || f.build.Features.DruidCantripReplacedAt != 3 {
		t.Fatalf("replacement %v", spells)
	}
	// A Druid with an incomplete row can't take the next level.
	incomplete := druidCaster(resourceBuild(t, "druid", 1, 10), CureWoundsSpell)
	incomplete.xp = clericLevelXP[2]
	if len(incomplete.sheet().DruidLevelChoices) != 0 {
		t.Fatal("offered from an incomplete row")
	}
	if _, err := BindAdvancementChoice(&incomplete.build, 1, "fixed"); err == nil {
		t.Fatal("advanced an incomplete row")
	}
}

// #721 then #702–#720: a later-class Druid takes each of its own rows by
// raising the class the multiclass fixture has, with XP from the total level.
func TestDruidRaisedAsALaterClass(t *testing.T) {
	for _, from := range []int{1, 4, 15} {
		level := 4 + from
		hp := 12 + 3*8 + from*7
		b := multiclassBuild("druid", ClassLevel{"fighter", 4}, ClassLevel{"druid", from})
		sheet, err := projectMulticlass(b, level, hp, clericLevelXP[level])
		if err != nil {
			t.Fatal(err)
		}
		sheet.Progression.CurrentXP = clericLevelXP[level+1] - 1
		if _, err := Advance(&b, sheet, level, "fixed", nil); err == nil {
			t.Fatalf("Druid %d raised below the XP", from)
		}
		sheet.Progression.CurrentXP = clericLevelXP[level+1]
		r, err := Advance(&b, sheet, level, "fixed", nil)
		if err != nil || r.Raised != "druid" || r.ClassLevel != from+1 || r.LevelAfter != level+1 || r.HPGain != 7 {
			t.Fatalf("Druid %d: %+v %v", from, r, err)
		}
		for _, id := range druidRowSources(from + 1) {
			if !slices.Contains(r.SourceIDs, id) {
				t.Errorf("Druid %d missing %s", from+1, id)
			}
		}
		after, err := projectMulticlass(b, level+1, hp+7, clericLevelXP[level+1])
		if err != nil {
			t.Fatal(err)
		}
		if uses, _ := resourceUses(after, FeatureWildShape); uses != WildShapeUses(from+1) {
			t.Errorf("Druid %d Wild Shape uses %d", from+1, uses)
		}
		if !slices.Equal(slotsOf(after), nonzero(FullCasterSlots(from+1))) {
			t.Errorf("Druid %d slots %v", from+1, slotsOf(after))
		}
		if _, ok := SupportedTransition(&b, after, level+1); ok {
			t.Errorf("Druid %d raised twice", from)
		}
	}
}
