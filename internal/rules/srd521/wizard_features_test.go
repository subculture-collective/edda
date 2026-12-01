package srd521

import (
	"slices"
	"testing"
)

func wizardAt(t *testing.T, level int) *featureBuild {
	t.Helper()
	return resourceBuild(t, "wizard", level, 10)
}

// spellsOf returns up to n spell IDs at level (and school when not empty) that
// the book does not already hold.
func spellsOf(book *WizardSpellbook, level int, school string, n int) []string {
	var out []string
	for _, s := range WizardSpellList() {
		if s.Level == level && (school == "" || s.School == school) && !slices.Contains(book.Book, s.ID) && len(out) < n {
			out = append(out, s.ID)
		}
	}
	return out
}

func TestInitialSpellbookHoldsSixLevelOneSpells(t *testing.T) {
	cantrips := wizardBook(1).Cantrips
	book := spellsOf(&WizardSpellbook{}, 1, "", 7)
	b, err := InitialSpellbook(cantrips, book[:6])
	if err != nil || len(b.Book) != 6 || len(b.Prepared) != 0 {
		t.Fatalf("%v %+v", err, b)
	}
	// The six recommendations are valid but never required.
	if _, err := InitialSpellbook(cantrips, WizardBookRecommendations); err != nil {
		t.Errorf("the recommendations: %v", err)
	}
	if slices.Equal(book[:6], WizardBookRecommendations) {
		t.Error("the sample book is the recommendation")
	}
	for reason, c := range map[string][]string{
		"five spells":      book[:5],
		"seven spells":     book,
		"a level 2 spell":  append(slices.Clone(book[:5]), spellsOf(&WizardSpellbook{}, 2, "", 1)...),
		"a cantrip":        append(slices.Clone(book[:5]), "acid-splash"),
		"a duplicate":      append(slices.Clone(book[:5]), book[0]),
		"a non-list spell": append(slices.Clone(book[:5]), "phantasmal-force"),
	} {
		if _, err := InitialSpellbook(cantrips, c); err == nil {
			t.Errorf("%s was accepted", reason)
		}
	}
	if _, err := InitialSpellbook(cantrips[:2], book[:6]); err == nil {
		t.Error("two cantrips were accepted")
	}
}

func TestCopyOwnSpellCostsOneHourAndTenGoldPerLevel(t *testing.T) {
	g := wizardAt(t, 5)
	two := spellsOf(g.build.Features.Spellbook, 2, "", 1)[0]
	g.build.Features.Spellbook.Book = append(g.build.Features.Spellbook.Book, two)
	before := slices.Clone(g.build.Features.Spellbook.Book)
	c, err := CopyOwnSpell(&g.build, 5, two, 2, 20)
	if err != nil || c.Hours != 2 || c.Gold != 20 {
		t.Fatalf("%v %+v", err, c)
	}
	if !slices.Equal(before, g.build.Features.Spellbook.Book) {
		t.Error("copying changed the own book")
	}
	// A level 1 spell costs one hour and 10 GP; extra offered is not charged.
	one := g.build.Features.Spellbook.Book[0]
	if c, err := CopyOwnSpell(&g.build, 5, one, 5, 100); err != nil || c.Hours != 1 || c.Gold != 10 {
		t.Errorf("%v %+v", err, c)
	}
	for reason, c := range map[string]struct {
		spell       string
		hours, gold int
	}{
		"one hour for level 2": {two, 1, 20},
		"19 GP for level 2":    {two, 2, 19},
		"found foreign text":   {spellsOf(g.build.Features.Spellbook, 1, "", 1)[0], 9, 999},
		"a non-list spell":     {"phantasmal-force", 9, 999},
		"a cantrip":            {"acid-splash", 9, 999},
	} {
		if _, err := CopyOwnSpell(&g.build, 5, c.spell, c.hours, c.gold); err == nil {
			t.Errorf("%s was accepted", reason)
		}
	}
	if _, err := CopyOwnSpell(&resourceBuild(t, "sorcerer", 5, 10).build, 5, one, 9, 99); err == nil {
		t.Error("a Sorcerer copied a spell")
	}
	if h, gp := CopyOwnSpellCost(9); h != 9 || gp != 90 {
		t.Errorf("level 9 costs %d hours and %d GP", h, gp)
	}
}

func TestPreparationFollowsTheTableAndTheOwnSlots(t *testing.T) {
	g := wizardAt(t, 2)
	book := g.build.Features.Spellbook
	book.Book = slices.Clone(append(book.Book, spellsOf(book, 2, "", 3)...))
	book.Prepared = nil
	book.Book = slices.Clone(book.Book)
	// A Wizard 2 prepares up to 5 spells, of level 1 only: two slot levels
	// exist at level 3, not at level 2.
	level1 := book.Book[:5]
	if err := PrepareSpells(&g.build, 2, level1); err != nil || !slices.Equal(book.Prepared, level1) {
		t.Fatalf("%v %v", err, book.Prepared)
	}
	if _, err := g.project(); err != nil {
		t.Fatalf("the prepared book does not project: %v", err)
	}
	// Level 2 has four level 1 slots and 0 level 2 slots, so a level 2 spell
	// is out of reach even though the book holds it.
	level2 := slices.IndexFunc(book.Book, func(id string) bool { s, _ := WizardListSpell(id); return s.Level == 2 })
	for reason, ids := range map[string][]string{
		"six at level 2":           append(slices.Clone(level1), book.Book[5]),
		"a duplicate":              {level1[0], level1[0]},
		"a spell outside the book": {spellsOf(book, 1, "", 1)[0]},
		"a spell above the slots":  {book.Book[level2]},
		"a cantrip":                {"acid-splash"},
	} {
		if err := PrepareSpells(&g.build, 2, ids); err == nil {
			t.Errorf("%s was accepted", reason)
		}
	}
	if !slices.Equal(book.Prepared, level1) {
		t.Errorf("a refusal changed the prepared spells: %v", book.Prepared)
	}
	// The same book at level 3 reaches level 2 spells.
	g3 := wizardAt(t, 3)
	b3 := g3.build.Features.Spellbook
	b3.Book = append(slices.Clone(b3.Book), spellsOf(b3, 2, "", 1)...)
	if err := PrepareSpells(&g3.build, 3, []string{b3.Book[len(b3.Book)-1]}); err != nil {
		t.Errorf("a level 3 Wizard prepares a level 2 spell: %v", err)
	}
	if err := PrepareSpells(&g3.build, 3, nil); err != nil || len(b3.Prepared) != 0 {
		t.Errorf("clearing: %v %v", err, b3.Prepared)
	}
	if err := PrepareSpells(&resourceBuild(t, "bard", 3, 10).build, 3, nil); err == nil {
		t.Error("a Bard prepared from a spellbook")
	}
	for level, want := range map[int]int{1: 4, 2: 5, 3: 6, 4: 7, 5: 9, 20: 25} {
		if WizardPreparedCount(level) != want {
			t.Errorf("level %d count", level)
		}
	}
}

func TestSignatureSpellsAreAlwaysPreparedAndUncounted(t *testing.T) {
	g := wizardAt(t, 20)
	book := g.build.Features.Spellbook
	level3 := spellsOf(book, 3, "", 4)
	book.Book = append(slices.Clone(book.Book), level3...)
	level2 := spellsOf(book, 2, "", 1)[0]
	book.Book = append(book.Book, level2)
	// A full prepared list still allows the two Signature Spells.
	book.Prepared = slices.Clone(book.Book[:25])
	if slices.Contains(book.Prepared, level3[0]) || slices.Contains(book.Prepared, level3[1]) {
		t.Fatal("the sample prepares a Signature candidate")
	}
	if err := ChooseSignatureSpells(&g.build, 20, level3[:2]); err != nil || len(book.Prepared) != 25 {
		t.Fatalf("%v %v", err, book.Signature)
	}
	sheet, err := g.project()
	if err != nil || len(sheet.Spellbook.Signature) != 2 {
		t.Fatalf("%v %+v", err, sheet.Spellbook)
	}
	if err := ChooseSignatureSpells(&g.build, 20, level3[2:4]); err == nil {
		t.Error("Signature Spells were chosen twice")
	}
	h := wizardAt(t, 20)
	hb := h.build.Features.Spellbook
	hb.Book = append(slices.Clone(hb.Book), level3...)
	hb.Book = append(hb.Book, level2)
	for reason, ids := range map[string][]string{
		"a duplicate":      {level3[0], level3[0]},
		"a level 2 spell":  {level3[0], level2},
		"a non-book spell": {level3[0], spellsOf(hb, 3, "", 1)[0]},
		"one spell":        {level3[0]},
		"three spells":     level3[:3],
	} {
		if err := ChooseSignatureSpells(&h.build, 20, ids); err == nil {
			t.Errorf("%s was accepted", reason)
		}
	}
	// A chosen Signature Spell is not also a counted prepared spell.
	hb.Prepared = []string{level3[0]}
	if err := ChooseSignatureSpells(&h.build, 20, level3[:2]); err == nil {
		t.Error("a Signature Spell counted against the prepared list")
	}
	hb.Prepared = nil
	if err := ChooseSignatureSpells(&wizardAt(t, 19).build, 19, level3[:2]); err == nil {
		t.Error("a level 19 Wizard chose Signature Spells")
	}
}

func TestEvocationSavantAddsTwoFreeEvocationSpells(t *testing.T) {
	g := wizardAt(t, 3)
	g.build.Features.Subclass = Evoker
	book := g.build.Features.Spellbook
	evocations := spellsOf(book, 1, "evocation", 2)
	evocations = append(evocations, spellsOf(book, 2, "evocation", 2)...)
	if len(evocations) < 4 {
		t.Fatalf("only %v", evocations)
	}
	before := len(book.Book)
	if err := ChooseEvocationSavant(&g.build, 3, []string{evocations[0], evocations[2]}); err != nil {
		t.Fatal(err)
	}
	if len(book.Book) != before+2 || len(book.Savant) != 2 || len(book.Prepared) != len(wizardBook(3).Prepared) {
		t.Errorf("book %d savant %v prepared %v", len(book.Book), book.Savant, book.Prepared)
	}
	if sheet, err := g.project(); err != nil || len(sheet.Spellbook.Savant) != 2 {
		t.Errorf("%v", err)
	}
	if err := ChooseEvocationSavant(&g.build, 3, []string{evocations[1], evocations[3]}); err == nil {
		t.Error("Evocation Savant was used twice")
	}
	l3 := spellsOf(book, 3, "evocation", 1)
	nonEvocation := spellsOf(&WizardSpellbook{}, 1, "abjuration", 1)
	for reason, c := range map[string]struct {
		subclass string
		level    int
		ids      []string
	}{
		"three spells":     {Evoker, 3, evocations[:3]},
		"one spell":        {Evoker, 3, evocations[:1]},
		"a level 3 spell":  {Evoker, 3, []string{evocations[0], l3[0]}},
		"a non-Evocation":  {Evoker, 3, []string{evocations[0], nonEvocation[0]}},
		"a non-Wizard one": {Evoker, 3, []string{evocations[0], "sacred-flame"}},
		"a cantrip":        {Evoker, 3, []string{evocations[0], "fire-bolt"}},
		"a duplicate":      {Evoker, 3, []string{evocations[0], evocations[0]}},
		"no subclass":      {"", 3, evocations[:2]},
		"level 2":          {Evoker, 2, evocations[:2]},
	} {
		h := wizardAt(t, max(c.level, 1))
		h.build.Features.Subclass = c.subclass
		if err := ChooseEvocationSavant(&h.build, c.level, c.ids); err == nil {
			t.Errorf("%s was accepted", reason)
		} else if len(h.build.Features.Spellbook.Savant) != 0 || len(h.build.Features.Spellbook.Book) != len(wizardBook(max(c.level, 1)).Book) {
			t.Errorf("%s changed the book", reason)
		}
	}
	// A book already holding the spell does not take it again.
	h := wizardAt(t, 3)
	h.build.Features.Subclass = Evoker
	h.build.Features.Spellbook.Book = append(h.build.Features.Spellbook.Book, evocations[0])
	if err := ChooseEvocationSavant(&h.build, 3, evocations[:2]); err == nil {
		t.Error("a spell already in the book was added")
	}
}
