package srd521

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func bardProgressionRows(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile("testdata/bard_progression.json")
	var rows []string
	if err != nil || json.Unmarshal(data, &rows) != nil || len(rows) != 20 {
		t.Fatal("invalid progression fixture", err)
	}
	return rows
}

func TestBardProgressionSourceRows(t *testing.T) {
	rows := map[string]CharacterRecord{}
	for _, r := range bardCatalogue(t).Records {
		rows[r.ID] = r
	}
	choices := bardProgressionRows(t)
	f := bardCaster(resourceBuild(t, "bard", 1, 16))
	for entry := range strings.SplitSeq(choices[0], "+") {
		_, id, _ := strings.Cut(entry, "/")
		f.build.Casting.SpellCohort.Spells = append(f.build.Casting.SpellCohort.Spells, id)
	}
	f.build.Features.InspirationSpent = 1
	f.build.Features.SlotsSpent = []int{1}
	for level := 2; level <= 20; level++ {
		f.xp = clericLevelXP[level] - 1
		if len(f.sheet().BardLevelChoices) > 0 {
			t.Fatal("offered unearned level")
		}
		entry := "fixed"
		if choices[level-1] != "" {
			entry += "+" + choices[level-1]
		}
		old, _ := json.Marshal(f.build)
		hp, err := BindAdvancementChoice(&f.build, level-1, entry)
		if err != nil {
			t.Fatalf("Bard %d: %v", level, err)
		}
		if _, err := Advance(&f.build, f.sheet(), level-1, hp, nil); err == nil {
			t.Fatal("unearned XP")
		}
		staged, _ := json.Marshal(f.build)
		if !slices.Equal(old, staged) {
			t.Fatal("staged choices changed sheet inputs")
		}
		f.xp++
		before := f.sheet()
		if len(before.BardLevelChoices) == 0 {
			t.Fatal("missing choices", level)
		}
		r, err := Advance(&f.build, before, level-1, hp, nil)
		row := rows[fmt.Sprintf("%slevel/bard/%d", subclassCatalogue, level)]
		if err != nil || r.HPGain != 7 || r.ClassLevel != level || r.BardChoices == "" || !slices.Contains(r.SourceIDs, row.ID) {
			t.Fatalf("Bard %d: %+v %v", level, r, err)
		}
		for _, ref := range row.Progression.FeatureRefs {
			if !slices.Contains(r.SourceIDs, ref) {
				t.Errorf("Bard %d missing %s", level, ref)
			}
		}
		f.level, f.hp = level, r.MaxHPAfter
		after := f.sheet()
		if after.Proficiency.Value != row.Progression.ProficiencyBonus || BardicInspirationDie(level) != row.Parameters["srd-5.2.1:mechanic/bard/bardic-die-sides"] {
			t.Errorf("Bard %d proficiency or inspiration die differs from catalogue", level)
		}
		checkValue := func(key string, got int) {
			t.Helper()
			want := 0
			for _, cell := range rows[subclassCatalogue+key].ValuesByLevel {
				if cell.Level == level {
					want = cell.Value
				}
			}
			if got != want {
				t.Errorf("Bard %d %s = %d, want %d", level, key, got, want)
			}
		}
		cantrips, prepared := bardHeld(f.build.Casting.SpellCohort.Spells, bardAlwaysPrepared(&f.build, level), level)
		checkValue("choice/bard/cantrips", cantrips)
		checkValue("choice/bard/prepared-spells", prepared)
		for slot := 1; slot <= 9; slot++ {
			key := fmt.Sprintf("spell-slot-%d", slot)
			checkValue("resource/bard/"+key, resourceMax(after, key))
		}
		// Jack of All Trades never stacks with Lore proficiency or Expertise.
		want := after.Abilities["wisdom"].Modifier.Value
		switch {
		case level >= 9:
			want += 2 * after.Proficiency.Value
		case level >= 3:
			want += after.Proficiency.Value
		default:
			want += after.Proficiency.Value / 2
		}
		if after.Skills["perception"].Value != want {
			t.Errorf("Bard %d Perception got %d, want %d", level, after.Skills["perception"].Value, want)
		}
		if !completeBardRow(&f.build, level) || len(after.BardLevelChoices) > 0 || f.build.Features.InspirationSpent != 1 || !slices.Equal(f.build.Features.SlotsSpent, []int{1}) {
			t.Fatal("bad saved level", level)
		}
		if level == 20 && (slices.Contains(f.build.Casting.SpellCohort.Spells, PowerWordHealSpell) || slices.Contains(f.build.Casting.SpellCohort.Spells, PowerWordKillSpell)) {
			t.Fatal("Words counted twice")
		}
		// Each fixture proves one row. Start the next from its own baseline.
		f.build.Advancement = nil
	}
}

func TestBardProgressionRejectsIncompleteAndRepeatedChoices(t *testing.T) {
	f := bardCaster(resourceBuild(t, "bard", 1, 16), MendingSpell, PrestidigitationSpell, CureWoundsSpell, DetectMagicID, SleepSpell, ThunderwaveSpell)
	f.xp = clericLevelXP[2]
	if _, err := Advance(&f.build, f.sheet(), 1, "fixed", nil); err == nil {
		t.Fatal("bypassed choices")
	}
	valid := "fixed+expertise/arcana/history+learn-bard-spell/heroism"
	for _, entry := range []string{"fixed", "roll+learn-bard-spell/heroism", "fixed+expertise/arcana/arcana+learn-bard-spell/heroism", valid + "+learn-discovery/bless", valid + "+swap-bard-spell/heroism/longstrider", valid + "+swap-bard-spell/sleep/longstrider+swap-bard-spell/detect-magic/heroism", valid + "+college-of-lore/nature/stealth/perception"} {
		if _, err := BindAdvancementChoice(&f.build, 1, entry); err == nil || f.build.casterStep != nil {
			t.Fatal("accepted", entry)
		}
	}
	if _, err := BindAdvancementChoice(&f.build, 1, valid); err != nil {
		t.Fatal(err)
	}
	if _, err := BindAdvancementChoice(&f.build, 1, "fixed"); err == nil || f.build.casterStep != nil {
		t.Fatal("reused a stale staged choice")
	}
	hp, err := BindAdvancementChoice(&f.build, 1, valid+"+swap-bard-cantrip/mending/vicious-mockery+swap-bard-spell/sleep/longstrider")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = Advance(&f.build, f.sheet(), 1, hp, nil); err != nil || f.build.Features.BardCantripReplacedAt != 2 || f.build.Features.BardSpellReplacedAt != 2 {
		t.Fatal("missing replacements", err)
	}
}
