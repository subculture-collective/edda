package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #884-#903: the slot and resource columns of the Paladin table.
func TestPaladinTableSlotsAndPreparedCounts(t *testing.T) {
	prepared := []int{2, 3, 4, 5, 6, 6, 7, 7, 9, 9, 10, 10, 11, 11, 12, 12, 14, 14, 15, 15}
	slots := [][5]int{
		{2}, {2}, {3}, {3}, {4, 2}, {4, 2}, {4, 3}, {4, 3}, {4, 3, 2}, {4, 3, 2},
		{4, 3, 3}, {4, 3, 3}, {4, 3, 3, 1}, {4, 3, 3, 1}, {4, 3, 3, 2}, {4, 3, 3, 2},
		{4, 3, 3, 3, 1}, {4, 3, 3, 3, 1}, {4, 3, 3, 3, 2}, {4, 3, 3, 3, 2},
	}
	for level := 1; level <= 20; level++ {
		got := RangerSlots(level)
		if PaladinPreparedCount(level) != prepared[level-1] || [5]int(got[:5]) != slots[level-1] {
			t.Errorf("level %d: prepared %d slots %v", level, PaladinPreparedCount(level), got)
		}
	}
}

// #877: the oath's ten spells arrive two at a time, don't count against the
// prepared spells and are cast with Charisma.
func TestDevotionSpellsAreAlwaysPreparedByLevel(t *testing.T) {
	for level, want := range map[int]int{2: 0, 3: 2, 4: 2, 5: 4, 8: 4, 9: 6, 12: 6, 13: 8, 16: 8, 17: 10, 20: 10} {
		g := paladinCaster(paladinBuild(t, level, 16))
		g.build.Features.Subclass = OathOfDevotion
		if level < PaladinOathLevel {
			g.build.Features.Subclass = ""
		}
		always := paladinAlwaysPrepared(&g.build, level)
		got := 0
		for _, id := range DevotionSpells(20) {
			if slices.Contains(always, id) {
				got++
			}
		}
		if got != want {
			t.Errorf("level %d: %d oath spells, want %d", level, got, want)
		}
		sheet := g.sheet()
		for _, id := range DevotionSpells(level) {
			if level < PaladinOathLevel {
				break
			}
			if _, cohort := CohortSpellByID(id); cohort && spellNamed(sheet, id) == nil {
				t.Errorf("level %d: %s is missing", level, id)
			}
		}
		if level >= PaladinOathLevel && (sheet.Spellcasting.Ability != "charisma" || paladinHeld(&g.build, level) != 0) {
			t.Errorf("level %d: %s held %d", level, sheet.Spellcasting.Ability, paladinHeld(&g.build, level))
		}
	}
	// A Paladin with no oath has none of them.
	if sheet := paladinCaster(paladinBuild(t, 9, 16)).sheet(); spellNamed(sheet, ShieldOfFaithSpell) != nil || spellNamed(sheet, BeaconOfHopeSpell) != nil {
		t.Error("a Paladin with no oath has oath spells")
	}
}

// #857: spells are added only while the count allows, of a level the Paladin
// has Paladin slots for, and one is replaced for each completed Long Rest.
func TestPaladinPreparesAndReplacesSpells(t *testing.T) {
	g := paladinCaster(paladinBuild(t, 1, 16))
	b := &g.build
	for _, id := range []string{CureWoundsSpell, DetectMagicID} {
		next, choice, err := ApplyPaladinSpellChoice(b, 1, "learn-paladin-spell/"+id)
		if err != nil || !slices.Equal(choice.Added, []string{id}) {
			t.Fatalf("learn %s: %+v %v", id, choice, err)
		}
		b = next
	}
	if len(g.build.Casting.SpellCohort.Spells) != 0 {
		t.Fatal("preview changed the saved build")
	}
	if _, _, err := ApplyPaladinSpellChoice(b, 1, "learn-paladin-spell/"+BlessSpell); err == nil {
		t.Error("a third spell was prepared at level 1")
	}
	g = paladinCaster(paladinBuild(t, 5, 16), CureWoundsSpell, DetectMagicID)
	for name, entry := range map[string]string{
		"level 3 spell at level 5": "learn-paladin-spell/" + RevivifySpell,
		"always prepared":          "learn-paladin-spell/" + DivineSmiteSpell,
		"already held":             "learn-paladin-spell/" + CureWoundsSpell,
		"another list":             "learn-paladin-spell/" + SacredFlameSpell,
		"swap before a rest":       "swap-paladin-spell/" + CureWoundsSpell + "/" + AidSpell,
		"two at once":              "swap-paladin-spell/a/b/c",
		"empty":                    "learn-paladin-spell/",
	} {
		if _, _, err := ApplyPaladinSpellChoice(&g.build, 5, entry); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	sheet := g.sheet()
	if sheet.PaladinReplacement != nil || !slices.ContainsFunc(sheet.CreationChoices, func(c CreationChoice) bool { return c.EntryID == "learn-paladin-spell/"+AidSpell }) {
		t.Fatalf("menu: %+v %+v", sheet.PaladinReplacement, sheet.CreationChoices)
	}
	rest := 0
	g.build.Features.LastLongRest = &rest
	sheet = g.sheet()
	if r := sheet.PaladinReplacement; r == nil || len(r.From) != 2 || !slices.ContainsFunc(r.To, func(c SpellChoice) bool { return c.ID == AidSpell }) {
		t.Fatalf("replacement: %+v", r)
	}
	next, choice, err := ApplyPaladinSpellChoice(&g.build, 5, "swap-paladin-spell/"+CureWoundsSpell+"/"+AidSpell)
	if err != nil || !slices.Equal(choice.Removed, []string{CureWoundsSpell}) || !slices.Equal(next.Casting.SpellCohort.Spells, []string{AidSpell, DetectMagicID}) {
		t.Fatalf("swap: %+v %v", choice, err)
	}
	if _, _, err := ApplyPaladinSpellChoice(next, 5, "swap-paladin-spell/"+AidSpell+"/"+CureWoundsSpell); err == nil || !strings.Contains(err.Error(), "Long Rest") {
		t.Errorf("a second replacement for one rest: %v", err)
	}
}

// #863: one Divine Smite without a slot, at level 1, each Long Rest.
func TestPaladinsSmiteCastsOnceWithoutASlot(t *testing.T) {
	g := paladinCaster(paladinBuild(t, 5, 16))
	sheet := g.sheet()
	smite, _ := CohortSpellByID(DivineSmiteSpell)
	if s := spellNamed(sheet, DivineSmiteSpell); s == nil || !slices.ContainsFunc(s.Choices, func(c SpellChoice) bool { return c.ID == CohortPaladinSmite }) {
		t.Fatalf("Divine Smite: %+v", s)
	}
	if reason := PaladinSmiteReason(&g.build, 5, smite, 1); reason != "" {
		t.Fatal(reason)
	}
	if PaladinSmiteReason(&g.build, 5, smite, 2) == "" || PaladinSmiteReason(&g.build, 1, smite, 1) == "" {
		t.Error("an upcast or a level 1 Paladin used Paladin's Smite")
	}
	g.build.Features.PaladinSmiteSpent = 1
	if PaladinSmiteReason(&g.build, 5, smite, 1) == "" {
		t.Error("a second cast without a slot")
	}
	if got := resourceMap(g.sheet())[ResourcePaladinsSmite]; got != "0/1" {
		t.Errorf("resource %s", got)
	}
}
