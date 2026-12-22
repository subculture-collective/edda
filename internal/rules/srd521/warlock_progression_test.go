package srd521

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// warlockProgressionFixture is a casting Warlock of level from that made the
// fixture's choices of every level up to it, and the next level's entry.
func warlockProgressionFixture(t *testing.T, from int) (*featureBuild, string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/warlock_progression.json")
	var rows []string
	if err != nil || json.Unmarshal(raw, &rows) != nil || len(rows) != 20 {
		t.Fatal("invalid progression fixture", err)
	}
	f := resourceBuild(t, "warlock", from, 16)
	f.build.Casting = &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: WarlockCastProfile, Entitled: true}}
	features := f.build.Features
	for level, row := range rows[:from] {
		if row == "" {
			continue
		}
		for entry := range strings.SplitSeq(row, "+") {
			if entry == "subclass/"+FiendPatron {
				features.Subclass = FiendPatron
				continue
			}
			next, _, err := ApplyWarlockChoice(&f.build, level+1, entry)
			if err != nil {
				t.Fatalf("level %d %s: %v", level+1, entry, err)
			}
			f.build, features = *next, next.Features
		}
	}
	features.PactSlotsSpent = 1
	entry := "fixed"
	if from < 20 {
		f.xp = clericLevelXP[from+1]
		if rows[from] != "" {
			entry += "+" + rows[from]
		}
	}
	return f, entry
}

// #1558–#1577: each level applies its own row once, with its Pact slots,
// sources and choices, only with the XP earned.
func TestWarlockProgressionRows(t *testing.T) {
	records := map[string]CharacterRecord{}
	for _, r := range warlockCatalogue(t).Records {
		records[r.ID] = r
	}
	for from := 1; from <= 20; from++ {
		t.Run(fmt.Sprint(from), func(t *testing.T) {
			f, entry := warlockProgressionFixture(t, from)
			level := from + 1
			before := f.sheet()
			if level > 20 {
				if _, err := BindAdvancementChoice(&f.build, from, entry); err == nil || len(before.WarlockLevelChoices) != 0 {
					t.Fatal("offered unsupported row")
				}
				return
			}
			f.xp--
			unearned := f.sheet()
			if len(unearned.WarlockLevelChoices) != 0 {
				t.Fatal("offered before the XP")
			}
			// A level with no new choice may still offer replacements.
			if len(before.WarlockLevelChoices) == 0 {
				t.Fatal("no choices offered")
			}
			raw := f.stats(nil)
			hp, err := BindAdvancementChoice(&f.build, from, entry)
			if err != nil {
				t.Fatal(err)
			}
			dice := new(hpAdapterDice)
			if _, err := Advance(&f.build, unearned, from, "roll", dice); err == nil || dice.calls > 0 || !slices.Equal(raw, f.stats(nil)) {
				t.Fatal("preview or missing XP mutated build or rolled HP")
			}
			f.xp++
			r, err := Advance(&f.build, before, from, hp, nil)
			row := records[fmt.Sprintf("%slevel/warlock/%d", subclassCatalogue, level)]
			if err != nil || r.ClassLevel != level || r.HPGain != 7 || !slices.Contains(r.SourceIDs, row.ID) || r.WarlockChoices == "" {
				t.Fatalf("wrong receipt: %+v %v", r, err)
			}
			for _, ref := range row.Progression.FeatureRefs {
				if !strings.HasSuffix(ref, "/subclass-feature") && !slices.Contains(r.SourceIDs, ref) {
					t.Errorf("missing %s", ref)
				}
			}
			f.level, f.hp = level, r.MaxHPAfter
			sheet := f.sheet()
			if sheet.Proficiency.Value != row.Progression.ProficiencyBonus || len(sheet.WarlockLevelChoices) != 0 || f.build.HitDice != level || !completeWarlockRow(&f.build, level) || f.build.Features.PactSlotsSpent != 1 {
				t.Fatal("wrong saved row")
			}
			if _, err := Advance(&f.build, sheet, level, "fixed", nil); err == nil {
				t.Fatal("advanced twice")
			}
		})
	}
}

// #1558–#1577: a missing, extra, ineligible or repeated choice leaves the
// build as it was, and each replacement is allowed once.
func TestWarlockProgressionRefusesAndReplaces(t *testing.T) {
	cases := []struct {
		from        int
		entry, want string
	}{
		{1, "fixed", "choose 1 for New prepared spell"},
		{1, "fixed+invocation/misty-visions+spell/comprehend-languages", "choose 2 for New Eldritch Invocation"},
		{1, "fixed+invocation/misty-visions+invocation/misty-visions+spell/comprehend-languages", "already have"},
		{1, "fixed+invocation/misty-visions+invocation/eldritch-mind+spell/counterspell", "invalid prepared Warlock spell"},
		{1, "fixed+invocation/misty-visions+invocation/witch-sight+spell/comprehend-languages", "needs Warlock level"},
		{2, "fixed+spell/hold-person", "choose 1 for Warlock subclass"},
		{3, "fixed+cantrip/mage-hand+spell/mind-spike+arcanum/circle-of-death", "offered for Warlock level 4"},
		{10, "fixed+spell/scrying", "choose 1 for Mystic Arcanum"},
		{10, "fixed+spell/scrying+arcanum/finger-of-death", "next Mystic Arcanum tier"},
		{5, "fixed+spell/dispel-magic+replace-spell/bane/hex+replace-spell/charm-person/fear", "too many choices"},
		{5, "fixed+spell/dispel-magic+replace-invocation/pact-of-the-blade/eldritch-mind", "needs pact-of-the-blade"},
	}
	for _, c := range cases {
		f, _ := warlockProgressionFixture(t, c.from)
		sheet := f.sheet()
		raw := f.stats(nil)
		_, err := BindAdvancementChoice(&f.build, c.from, c.entry)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%d %s: %v, want %q", c.from, c.entry, err, c.want)
		}
		if _, ok := SupportedTransition(&f.build, sheet, c.from); ok || !slices.Equal(raw, f.stats(nil)) {
			t.Errorf("%d %s: staged or mutated", c.from, c.entry)
		}
	}
	// Level 6 with one replacement of each kind.
	f, entry := warlockProgressionFixture(t, 5)
	entry += "+replace-cantrip/chill-touch/poison-spray+replace-spell/bane/fear+replace-invocation/armor-of-shadows/devils-sight"
	sheet := f.sheet()
	if _, err := BindAdvancementChoice(&f.build, 5, entry); err != nil {
		t.Fatal(err)
	}
	if _, err := Advance(&f.build, sheet, 5, "fixed", nil); err != nil {
		t.Fatal(err)
	}
	held := f.build.Casting.SpellCohort.Spells
	got := f.build.Features
	if !slices.Contains(held, "poison-spray") || slices.Contains(held, "chill-touch") || !slices.Contains(held, "fear") || slices.Contains(held, "bane") ||
		!slices.Contains(got.Invocations, "devils-sight") || slices.Contains(got.Invocations, "armor-of-shadows") ||
		got.CantripReplacedAt != 6 || got.SpellReplacedAt != 6 || got.InvocationReplacedAt != 6 {
		t.Fatalf("replacements: %v %+v", held, got)
	}
}
