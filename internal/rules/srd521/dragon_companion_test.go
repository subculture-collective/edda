package srd521

import (
	"slices"
	"testing"
)

func TestDragonCompanionChoices(t *testing.T) {
	for _, level := range []int{17, 18, 19, 20} {
		f, _ := sorcererProgressionFixture(t, level)
		sheet := f.sheet()
		index := slices.IndexFunc(sheet.Spellcasting.Spells, func(s Spell) bool { return s.ID == SummonDragonSpell })
		if index < 0 {
			t.Fatal("missing Draconic Spell")
		}
		spell := sheet.Spellcasting.Spells[index]
		if level == 17 {
			if len(spell.Choices) != 25 || len(spell.Components) != 3 {
				t.Fatal("premature companion")
			}
			continue
		}
		if len(spell.Choices) != 100 || !slices.Equal(spell.Components, []string{"verbal", "somatic"}) {
			t.Fatalf("level %d options %d, components %v", level, len(spell.Choices), spell.Components)
		}
		seen := map[string]bool{}
		for _, c := range spell.Choices {
			mode, ok := ParseDragonCast(c.ID)
			if !ok || seen[c.ID] || mode.Free != c.Slotless {
				t.Fatal(c)
			}
			seen[c.ID] = true
		}
	}
}

func TestDragonCompanionRejectsInvalidCasts(t *testing.T) {
	for _, tc := range []struct {
		level, slot int
		entry       string
	}{
		{17, 0, "summon-dragon:free-fire-cold"},
		{17, 5, "summon-dragon:brief-fire-cold"},
		{18, 0, "summon-dragon:fire-cold"},
		{18, 5, "summon-dragon:free-fire-cold"},
		{18, 0, "summon-dragon:free-brief-brief-fire-cold"},
		{18, 0, "summon-dragon:free-brief-fire-force"},
		{18, 0, "summon-dragon:free-brief"},
		{18, 0, "fly:free-fire-cold"},
	} {
		f, _ := sorcererProgressionFixture(t, tc.level)
		if _, err := BeginCohortCast(&f.build, f.sheet(), tc.entry, tc.slot, "cast", 10); err == nil {
			t.Fatalf("accepted %+v", tc)
		}
	}
	for _, voice := range []bool{false, true} {
		f, _ := sorcererProgressionFixture(t, 18)
		f.build.Casting.Verbal, f.build.Casting.Somatic = voice, !voice
		if _, err := BeginCohortCast(&f.build, f.sheet(), "summon-dragon:free-brief-acid-fire", 0, "cast", 10); err == nil || f.build.Features.DragonCompanionSpent != 0 {
			t.Fatal("waived verbal or somatic requirement")
		}
	}
}
