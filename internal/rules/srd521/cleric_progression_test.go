package srd521

import (
	"slices"
	"strings"
	"testing"
)

// completeProgressionCleric is an independently built prior row. It uses only
// contracts available to the isolated casting fixture.
func completeProgressionCleric(t *testing.T, level int) *featureBuild {
	t.Helper()
	b := resourceBuild(t, "cleric", level, 10)
	b.build.Abilities["wisdom"] = 16
	b.build.Features.DivineOrder = DivineOrderProtector
	if level >= subclassLevel {
		b.build.Features.Subclass = LifeDomain
	}
	if level >= DivineStrikeLevel {
		b.build.Features.BlessedStrikes = BlessedStrikesDivine
	}
	domain := clericAlwaysPrepared(&b.build, level)
	var cantrips, spells []string
	for _, spell := range ClericSpellList() {
		if _, ok := CohortSpellByID(spell.ID); !ok || slices.Contains(domain, spell.ID) || (spell.Level > 0 && FullCasterSlots(level)[spell.Level-1] == 0) {
			continue
		}
		if spell.Level == 0 && len(cantrips) < ClericCantrips(level) {
			cantrips = append(cantrips, spell.ID)
		}
		if spell.Level > 0 && len(spells) < ClericPreparedCount(level) {
			spells = append(spells, spell.ID)
		}
	}
	b.build.Casting = &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: ClericCastProfile, Entitled: true, Spells: append(cantrips, spells...)}}
	if !completeClericRow(&b.build, level) {
		t.Fatalf("incomplete constructed Cleric %d: %+v", level, b.build)
	}
	return b
}

func testClericEntries(groups []CasterLevelChoice) string {
	parts := []string{"fixed"}
	for _, group := range groups {
		if len(group.Replace) != 0 {
			continue
		}
		for i := 0; i < group.Count; i++ {
			parts = append(parts, group.Verb+"/"+group.Options[i])
		}
	}
	return strings.Join(parts, "+")
}

func TestClericProgressionLifeDomain(t *testing.T) {
	f := completeProgressionCleric(t, 2)
	f.xp = clericLevelXP[3]
	entry := testClericEntries(f.sheet().ClericLevelChoices)
	if _, err := BindAdvancementChoice(&f.build, 2, entry); err != nil {
		t.Fatal(err)
	}
	next := f.build.casterStep.after
	if !slices.Contains(f.build.Casting.SpellCohort.Spells, CureWoundsSpell) || slices.Contains(next.Casting.SpellCohort.Spells, CureWoundsSpell) || !slices.Contains(clericAlwaysPrepared(next, 3), CureWoundsSpell) {
		t.Fatal("Cure Wounds must move from prepared to always prepared only on the proposed row")
	}
	if strings.Count(entry, "learn-spell/") != 2 || !strings.Contains(f.build.CasterSummary(), "cure wounds") {
		t.Fatal("preview must identify the domain grant and fill both open places")
	}
	for _, bad := range []string{
		strings.Replace(entry, "subclass/life-domain", "subclass/forged/life-domain", 1),
		strings.Replace(entry, "subclass/life-domain", "subclass/evoker", 1),
		entry + "+subclass/life-domain", entry + "+learn-spell/cure-wounds", entry + "+blessed-strikes/divine-strike",
	} {
		if _, err := BindAdvancementChoice(&f.build, 2, bad); err == nil || f.build.casterStep != nil {
			t.Fatalf("accepted %q", bad)
		}
	}
}

func TestClericProgressionThaumaturge(t *testing.T) {
	f := completeProgressionCleric(t, 9)
	f.xp = clericLevelXP[10]
	f.build.Features.DivineOrder = DivineOrderThaumaturge
	if len(f.sheet().ClericLevelChoices) != 0 {
		t.Fatal("missing extra cantrip accepted")
	}
	held := f.build.Casting.SpellCohort
	held.Spells = append(held.Spells, "thaumaturgy")
	entry := testClericEntries(f.sheet().ClericLevelChoices)
	if _, err := BindAdvancementChoice(&f.build, 9, entry); err != nil {
		t.Fatal(err)
	}
	after := f.build.casterStep.after
	if n, _ := clericHeld(after.Casting.SpellCohort.Spells, LifeDomainSpells(10)); n != 6 {
		t.Fatalf("got %d cantrips", n)
	}
}

func TestClericProgressionNeedsTrustedPriorRow(t *testing.T) {
	for name, change := range map[string]func(*Build){
		"wrong profile":           func(b *Build) { b.Features.Profile = "unknown" },
		"missing casting grant":   func(b *Build) { b.Casting.SpellCohort.Entitled = false },
		"missing Divine Order":    func(b *Build) { b.Features.DivineOrder = "" },
		"different subclass":      func(b *Build) { b.Features.Subclass = Evoker },
		"unknown Blessed Strikes": func(b *Build) { b.Features.BlessedStrikes = "both" },
		"missing Blessed Strikes": func(b *Build) { b.Features.BlessedStrikes = "" },
	} {
		t.Run(name, func(t *testing.T) {
			f := completeProgressionCleric(t, 11)
			change(&f.build)
			if _, err := BindAdvancementChoice(&f.build, 11, "fixed"); err == nil || f.build.casterStep != nil {
				t.Fatal("staged untrusted row")
			}
		})
	}
}
