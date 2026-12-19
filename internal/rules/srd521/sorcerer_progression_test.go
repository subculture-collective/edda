package srd521

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func sorcererProgressionFixture(t *testing.T, from int) (*featureBuild, string) {
	t.Helper()
	raw, err := os.ReadFile("testdata/sorcerer_progression.json")
	var rows []string
	if err != nil || json.Unmarshal(raw, &rows) != nil || len(rows) != 20 {
		t.Fatal("invalid progression fixture", err)
	}
	f := arcaneCaster(resourceBuild(t, "sorcerer", from, 16))
	features := f.build.Features
	if from >= 3 {
		features.Subclass, features.DraconicHP = DraconicSorcery, true
		f.hp += from
	}
	for _, row := range rows[:from] {
		for entry := range strings.SplitSeq(row, "+") {
			choice := strings.Split(entry, "/")
			switch choice[0] {
			case "affinity":
				features.ElementalAffinity = choice[1]
			case "learn-metamagic":
				features.Metamagic = append(features.Metamagic, choice[1:]...)
			case "learn-sorcerer-cantrip", "learn-sorcerer-spell":
				cohort := f.build.Casting.SpellCohort
				cohort.Spells = append(cohort.Spells, choice[1])
			}
		}
	}
	features.SlotsSpent = []int{1}
	features.InnateSorcerySpent = 1
	if from >= 2 {
		features.SorceryPointsSpent = 1
	}
	entry := "fixed"
	if from < 20 {
		f.xp = clericLevelXP[from+1]
		if rows[from] != "" {
			entry += "+" + rows[from]
		}
	}
	return f, entry
}

func TestSorcererProgressionRows(t *testing.T) {
	records := map[string]CharacterRecord{}
	for _, r := range sorcererCatalogue(t).Records {
		records[r.ID] = r
	}
	for from := 1; from <= 20; from++ {
		t.Run(fmt.Sprint(from), func(t *testing.T) {
			f, entry := sorcererProgressionFixture(t, from)
			level := from + 1
			before := f.sheet()
			if level > 20 {
				if _, err := BindAdvancementChoice(&f.build, from, entry); err == nil || len(before.SorcererLevelChoices) != 0 {
					t.Fatal("offered unsupported row")
				}
				return
			}
			f.xp--
			unearned := f.sheet()
			if len(unearned.SorcererLevelChoices) != 0 || len(before.SorcererLevelChoices) == 0 {
				t.Fatal("wrong XP availability")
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
			row := records[fmt.Sprintf("%slevel/sorcerer/%d", subclassCatalogue, level)]
			wantHP := 6
			if level == 3 {
				wantHP += 3
			} else if level >= 4 {
				wantHP++
			}
			if err != nil || r.ClassLevel != level || r.HPGain != wantHP || !slices.Contains(r.SourceIDs, row.ID) || r.SorcererChoices == "" {
				t.Fatalf("wrong receipt: %+v %v", r, err)
			}
			for _, ref := range row.Progression.FeatureRefs {
				if !slices.Contains(r.SourceIDs, ref) {
					t.Errorf("missing %s", ref)
				}
			}
			f.level, f.hp = level, r.MaxHPAfter
			sheet := f.sheet()
			if sheet.Proficiency.Value != row.Progression.ProficiencyBonus || len(sheet.SorcererLevelChoices) != 0 || f.build.HitDice != level || !completeSorcererRow(&f.build, level) {
				t.Fatal("wrong saved row")
			}
			check := func(key string, got int) {
				t.Helper()
				expected := 0
				for _, cell := range records[subclassCatalogue+key].ValuesByLevel {
					if cell.Level == level {
						expected = cell.Value
					}
				}
				if got != expected {
					t.Errorf("%s: got %d want %d", key, got, expected)
				}
			}
			cantrips, prepared := sorcererHeld(f.build.Casting.SpellCohort.Spells, sorcererAlwaysPrepared(&f.build, level))
			check("choice/sorcerer/cantrips", cantrips)
			check("choice/sorcerer/prepared-spells", prepared)
			check("choice/sorcerer/metamagic", len(f.build.Features.Metamagic))
			check("resource/sorcerer/sorcery-points", resourceMax(sheet, ResourceSorceryPoints))
			for i := 1; i <= 9; i++ {
				slot := fmt.Sprintf("spell-slot-%d", i)
				check("resource/sorcerer/"+slot, resourceMax(sheet, slot))
			}
		})
	}
}

func TestSorcererProgressionGrantsDragonCompanion(t *testing.T) {
	f, entry := sorcererProgressionFixture(t, 17)
	before := f.sheet()
	if before.Progression.NextLevelXP != 265000 {
		t.Fatalf("wrong XP for level 18: %+v", before.Progression)
	}
	if _, ok := capability(before, "dragon-companion"); ok {
		t.Fatal("Dragon Companion before level 18")
	}
	for _, bad := range []string{
		"fixed",
		entry + "+learn-sorcerer-spell/misty-step",
		entry + "+subclass/draconic-sorcery",
		entry + "+dragon-companion/free",
		entry + "+learn-metamagic/heightened-spell/seeking-spell",
	} {
		if _, err := BindAdvancementChoice(&f.build, 17, bad); err == nil {
			t.Errorf("accepted %s", bad)
		}
	}
	hp, err := BindAdvancementChoice(&f.build, 17, entry)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Advance(&f.build, before, 17, hp, nil)
	if err != nil {
		t.Fatal(err)
	}
	f.level, f.hp = r.LevelAfter, r.MaxHPAfter
	after := f.sheet()
	companion, ok := capability(after, "dragon-companion")
	if !ok || !slices.Contains(r.SourceIDs, companion.SourceID) || !strings.Contains(r.SorcererChoices, "Dragon Companion") {
		t.Fatalf("missing Dragon Companion in saved row and receipt: %+v, %+v", companion, r)
	}
	if after.Progression.LevelXP != 265000 || after.Progression.NextLevelXP != 305000 || after.Proficiency.Value != 6 || resourceMax(after, "spell-slot-5") != 3 {
		t.Fatalf("wrong Sorcerer level 18 projection: %+v", after.Progression)
	}
}

func TestSorcererProgressionRejectsInvalidChoices(t *testing.T) {
	f, entry := sorcererProgressionFixture(t, 1)
	for _, bad := range []string{"fixed", entry + "+affinity/fire", entry + "+swap-metamagic/careful-spell/subtle-spell", entry + "+swap-sorcerer-spell/shield/sleep", strings.Replace(entry, "extended-spell", "careful-spell", 1), strings.Replace(entry, "shield", "fireball", 1), strings.Replace(entry, "shield", "magic-missile", 1), strings.Replace(entry, "shield", "sacred-flame", 1), entry + "+learn-sorcerer-spell/sleep"} {
		if _, err := BindAdvancementChoice(&f.build, 1, bad); err == nil || f.build.casterStep != nil {
			t.Errorf("accepted %s", bad)
		}
	}
	prior, third := sorcererProgressionFixture(t, 2)
	for _, bad := range []string{strings.Replace(third, "subclass/draconic-sorcery+", "", 1), strings.Replace(third, DraconicSorcery, "champion", 1), third + "+subclass/draconic-sorcery", strings.Replace(third, "blur", "chromatic-orb", 1)} {
		if _, err := BindAdvancementChoice(&prior.build, 2, bad); err == nil || prior.build.Features.Subclass != "" {
			t.Fatalf("accepted %s", bad)
		}
	}
	g, next := sorcererProgressionFixture(t, 3)
	g.build.Features.DraconicHP = false
	if _, err := BindAdvancementChoice(&g.build, 3, next); err == nil {
		t.Fatal("advanced without prior HP grant")
	}
	g.hp -= 3
	if len(g.sheet().SorcererLevelChoices) != 0 {
		t.Fatal("legacy fixture gained eligibility")
	}
	f.build.Features.DraconicHP = true
	if _, err := f.project(); err == nil {
		t.Fatal("early Draconic HP")
	}
}

func TestDraconicSpellsProjectAtTheirClassLevels(t *testing.T) {
	grants := []string{"alter-self", "chromatic-orb", "command", "dragons-breath", "fear", "fly", "arcane-eye", "charm-monster", "legend-lore", "summon-dragon"}
	for level, count := range map[int]int{2: 0, 3: 4, 4: 4, 5: 6, 6: 6, 7: 8, 8: 8, 9: 10, 20: 10} {
		f, _ := sorcererProgressionFixture(t, level)
		sheet := f.sheet()
		if !slices.Equal(sorcererAlwaysPrepared(&f.build, level), grants[:count]) {
			t.Fatalf("level %d grant list", level)
		}
		for _, id := range grants[:count] {
			spell := spellNamed(sheet, id)
			if spell == nil || !spell.Known || !spell.Prepared || !spell.Playable || !CohortEntitledAt(&f.build, level, id) {
				t.Errorf("level %d missing playable %s", level, id)
			}
		}
		if _, n := sorcererHeld(f.build.Casting.SpellCohort.Spells, grants[:count]); n != SorcererPreparedCount(level) {
			t.Fatalf("level %d lost a preparation", level)
		}
	}
}

func TestDraconicSubclassFreesPriorPreparation(t *testing.T) {
	f, entry := sorcererProgressionFixture(t, 2)
	cohort := f.build.Casting.SpellCohort
	cohort.Spells[len(cohort.Spells)-1] = ChromaticOrbSpell
	before := f.sheet()
	if len(before.SorcererLevelChoices) < 2 || before.SorcererLevelChoices[1].Count != 3 {
		t.Fatalf("expected three open preparations: %+v", before.SorcererLevelChoices)
	}
	if _, err := BindAdvancementChoice(&f.build, 2, entry); err == nil {
		t.Fatal("counted Chromatic Orb twice")
	}
	entry = strings.Replace(entry, "subclass/draconic-sorcery+", "", 1) + "+learn-sorcerer-spell/shield+subclass/draconic-sorcery"
	if _, err := BindAdvancementChoice(&f.build, 2, entry); err != nil {
		t.Fatal(err)
	}
}
