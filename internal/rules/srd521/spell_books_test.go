package srd521

import (
	"slices"
	"strings"
	"testing"
)

const (
	bookItem   = "00000000-0000-0000-0000-0000000000b1"
	otherItem  = "00000000-0000-0000-0000-0000000000b2"
	bookWizard = "00000000-0000-0000-0000-0000000000c1"
)

// bookish is a level 5 Wizard whose spellbook is an item and holds two level 2
// spells of which one is prepared.
func bookish(t *testing.T) (*featureBuild, *WizardSpellbook) {
	t.Helper()
	g := wizardAt(t, 5)
	s := g.build.Features.Spellbook
	s.Item = bookItem
	s.Book = append(s.Book, spellsOf(s, 2, "", 2)...)
	s.Prepared = append(slices.Clone(s.Prepared[:2]), s.Book[len(s.Book)-2])
	return g, s
}

func offerIDs(o *BookOffer) []string {
	var out []string
	for _, s := range o.Spells {
		out = append(out, s.ID)
	}
	return out
}

func sameSpells(a, b []string) bool {
	a, b = slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b))
	return slices.Equal(a, b)
}

func TestABackupCopiesTheOwnBookAtItsOwnPrice(t *testing.T) {
	g, s := bookish(t)
	blank := OwnedBook{ID: BlankBookID}
	offer, err := OfferBook(&g.build, 5, otherItem, bookWizard, blank)
	if err != nil || offer.Work != WorkBackup || !sameSpells(offerIDs(offer), s.Book) {
		t.Fatalf("%v %+v", err, offer)
	}
	// One level 1 and one level 2 spell: 1 + 2 hours and 10 + 20 GP.
	chosen := []string{s.Book[0], s.Book[len(s.Book)-1]}
	w, err := PlanBookWork(&g.build, offer, blank, chosen, false)
	if err != nil || w.Hours != 3 || w.PriceCP != 3000 || !sameSpells(w.IDs(), chosen) {
		t.Fatalf("%v %+v", err, w)
	}
	before := s.clone()
	previous, holds, err := ApplyBookWork(&g.build, 5, w, otherItem, blank)
	if err != nil || previous != nil || !sameSpells(holds, chosen) || !slices.Equal(s.Book, before.Book) || s.Item != bookItem {
		t.Fatalf("%v previous %v holds %v book %+v", err, previous, holds, s)
	}
	// The copy can take more spells later, but not one it already holds.
	backup := OwnedBook{ID: SpellbookID, Owner: bookWizard, Spells: holds}
	offer, err = OfferBook(&g.build, 5, otherItem, bookWizard, backup)
	if err != nil || offer.Work != WorkAdd || !offer.Use || len(offer.Spells) != len(s.Book)-2 || len(offer.Holds) != 2 {
		t.Fatalf("%v %+v", err, offer)
	}
	if _, err := PlanBookWork(&g.build, offer, backup, chosen[:1], false); err == nil {
		t.Error("wrote a spell twice in one book")
	}
	backup.Spells = slices.Clone(s.Book)
	if offer, _ = OfferBook(&g.build, 5, otherItem, bookWizard, backup); offer.Work != "" || offer.Reason == "" || !offer.Use {
		t.Errorf("a full copy: %+v", offer)
	}
}

func TestALostBookIsRebuiltFromPreparedSpells(t *testing.T) {
	g, s := bookish(t)
	blank := OwnedBook{ID: BlankBookID}
	s.Away = true
	offer, err := OfferBook(&g.build, 5, otherItem, bookWizard, blank)
	if err != nil || offer.Work != WorkNew || !sameSpells(offerIDs(offer), s.Prepared) {
		t.Fatalf("%v %+v", err, offer)
	}
	unprepared := slices.IndexFunc(s.Book, func(id string) bool { return !slices.Contains(s.Prepared, id) })
	if _, err := PlanBookWork(&g.build, offer, blank, []string{s.Book[unprepared]}, false); err == nil {
		t.Error("rebuilt a spell that isn't prepared")
	}
	// Two of the three prepared spells, levels 1 and 2.
	w, err := PlanBookWork(&g.build, offer, blank, s.Prepared[1:], false)
	if err != nil || w.Hours != 3 || w.PriceCP != 3000 {
		t.Fatalf("%v %+v", err, w)
	}
	old, prepared := slices.Clone(s.Book), slices.Clone(s.Prepared)
	previous, holds, err := ApplyBookWork(&g.build, 5, w, otherItem, blank)
	if err != nil || holds != nil || !slices.Equal(previous, old) {
		t.Fatalf("%v previous %v holds %v", err, previous, holds)
	}
	if s.Item != otherItem || s.Away || !sameSpells(s.Book, prepared[1:]) || !slices.Equal(s.Prepared, prepared) || !slices.Equal(s.Remembered, prepared[:1]) {
		t.Fatalf("the new book: %+v", s)
	}
	// The third spell is still prepared, and can be written at the same price.
	offer, err = OfferBook(&g.build, 5, otherItem, bookWizard, OwnedBook{ID: SpellbookID, Owner: bookWizard})
	if err != nil || offer.Work != WorkWrite || !slices.Equal(offerIDs(offer), prepared[:1]) {
		t.Fatalf("%v %+v", err, offer)
	}
	lost := g.build
	features := g.build.Features.clone()
	lost.Features = &features
	if w, err = PlanBookWork(&g.build, offer, OwnedBook{}, prepared[:1], false); err != nil || w.Hours != 1 || w.PriceCP != 1000 {
		t.Fatalf("%v %+v", err, w)
	}
	if _, _, err := ApplyBookWork(&g.build, 5, w, otherItem, OwnedBook{}); err != nil || !sameSpells(s.Book, prepared) || len(s.Remembered) != 0 {
		t.Fatalf("%v %+v", err, s)
	}
	// Preparing something else forgets a spell that is in no book.
	if err := PrepareSpells(&lost, 5, prepared[1:]); err != nil || len(lost.Features.Spellbook.Remembered) != 0 {
		t.Fatalf("%v %+v", err, lost.Features.Spellbook)
	}
	if err := PrepareSpells(&lost, 5, prepared); err == nil {
		t.Error("prepared a forgotten spell")
	}
}

func TestNothingPreparedRebuildsNothing(t *testing.T) {
	g, s := bookish(t)
	s.Away, s.Prepared = true, nil
	if offer, err := OfferBook(&g.build, 5, otherItem, bookWizard, OwnedBook{ID: BlankBookID}); err != nil || offer.Work != "" || offer.Reason == "" {
		t.Errorf("%v %+v", err, offer)
	}
	if _, err := OfferBook(&resourceBuild(t, "sorcerer", 5, 10).build, 5, otherItem, bookWizard, OwnedBook{ID: BlankBookID}); err == nil {
		t.Error("a Sorcerer got a spellbook")
	}
}

func TestALostBookKeepsSignatureMasteryAndSavantRecords(t *testing.T) {
	g := wizardAt(t, 20)
	s := g.build.Features.Spellbook
	s.Item, g.build.Features.Subclass = bookItem, Evoker
	threes, savants := spellsOf(s, 3, "", 2), spellsOf(s, 2, "evocation", 2)
	s.Book = slices.Concat(s.Book, threes, savants)
	s.Signature, s.Savant, s.Prepared, s.Away = threes, savants, s.Prepared[:1], true
	blank := OwnedBook{ID: BlankBookID}
	offer, err := OfferBook(&g.build, 20, otherItem, bookWizard, blank)
	if err != nil {
		t.Fatal(err)
	}
	w, err := PlanBookWork(&g.build, offer, blank, slices.Concat(s.Prepared, s.Signature, s.Mastery), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyBookWork(&g.build, 20, w, otherItem, blank); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.Book, threes[0]) || !slices.Contains(s.Book, threes[1]) || slices.Contains(s.Book, savants[0]) || !slices.Equal(s.Savant, savants) {
		t.Errorf("%+v", s)
	}
}

func TestAnotherBookOfTheWizardTakesOver(t *testing.T) {
	g, s := bookish(t)
	backup := OwnedBook{ID: SpellbookID, Owner: bookWizard, Spells: slices.Clone(s.Prepared[:2])}
	for _, away := range []bool{false, true} {
		s.Away = away
		offer, err := OfferBook(&g.build, 5, otherItem, bookWizard, backup)
		if err != nil || !offer.Use || away != (offer.Work == "") {
			t.Fatalf("away %v: %v %+v", away, err, offer)
		}
	}
	offer, _ := OfferBook(&g.build, 5, otherItem, bookWizard, backup)
	w, err := PlanBookWork(&g.build, offer, backup, nil, true)
	if err != nil || w.Hours != 0 || w.PriceCP != 0 || len(w.Lacks) != 1 {
		t.Fatalf("%v %+v", err, w)
	}
	old, last := slices.Clone(s.Book), s.Prepared[2]
	previous, _, err := ApplyBookWork(&g.build, 5, w, otherItem, backup)
	if err != nil || !slices.Equal(previous, old) || s.Item != otherItem || s.Away || !slices.Equal(s.Book, backup.Spells) || !slices.Equal(s.Remembered, []string{last}) {
		t.Fatalf("%v %v %+v", err, previous, s)
	}
	if err := validateWizardSpellbook(5, "", s); err != nil {
		t.Error(err)
	}
	// Nobody else's book, and no text, becomes the Wizard's spellbook.
	notes := OwnedBook{ID: SpellNotesID, Spells: backup.Spells}
	if offer, err = OfferBook(&g.build, 5, bookItem, bookWizard, notes); err != nil || offer.Use {
		t.Fatalf("%v %+v", err, offer)
	}
	if _, err := PlanBookWork(&g.build, offer, notes, nil, true); err == nil {
		t.Error("used notes as a spellbook")
	}
}

func TestFoundSpellsNeedAReadableTextAndTheBook(t *testing.T) {
	g, s := bookish(t)
	new2, high := spellsOf(s, 2, "", 1)[0], spellsOf(s, 5, "", 1)[0]
	theirs := OwnedBook{ID: SpellbookID, Spells: []string{s.Book[0], high, new2}}
	offer, err := OfferBook(&g.build, 5, otherItem, bookWizard, theirs)
	if err != nil || offer.Work != "" || len(offer.Holds) != 0 || !strings.Contains(offer.Reason, "Identify") {
		t.Fatalf("read another Wizard's book: %v %+v", err, offer)
	}
	theirs.Readers = []string{bookWizard}
	notes := OwnedBook{ID: SpellNotesID, Spells: theirs.Spells}
	for name, k := range map[string]OwnedBook{"identified": theirs, "notes": notes} {
		// It names all three spells and offers the one the Wizard can copy.
		offer, err = OfferBook(&g.build, 5, otherItem, bookWizard, k)
		if err != nil || offer.Work != WorkFound || len(offer.Holds) != 3 || !slices.Equal(offerIDs(offer), []string{new2}) {
			t.Fatalf("%s: %v %+v", name, err, offer)
		}
	}
	w, err := PlanBookWork(&g.build, offer, notes, []string{new2}, false)
	if err != nil || w.Hours != 4 || w.PriceCP != 10000 {
		t.Fatalf("%v %+v", err, w)
	}
	s.Away = true
	if away, _ := OfferBook(&g.build, 5, otherItem, bookWizard, notes); away.Work != "" || len(away.Holds) != 3 {
		t.Errorf("copied without the book: %+v", away)
	}
	s.Away = false
	if _, holds, err := ApplyBookWork(&g.build, 5, w, "", notes); err != nil || holds != nil || !slices.Contains(s.Book, new2) || s.Item != bookItem {
		t.Fatalf("%v %v %+v", err, holds, s)
	}
	if offer, _ = OfferBook(&g.build, 5, otherItem, bookWizard, notes); offer.Work != "" || offer.Reason == "" {
		t.Errorf("offered a spell twice: %+v", offer)
	}
}

func TestABookThatIsAwayStopsItsStudy(t *testing.T) {
	g, s := bookish(t)
	ritual := "alarm"
	if !slices.Contains(s.Book, ritual) {
		s.Book = append(s.Book, ritual)
	}
	s.Prepared = slices.DeleteFunc(s.Prepared, func(id string) bool { return id == ritual })
	if _, inBook := arcaneAccess(&g.build, 5, ritual); !inBook {
		t.Fatal("the book lacks the Ritual")
	}
	s.Away = true
	if _, inBook := arcaneAccess(&g.build, 5, ritual); inBook {
		t.Error("read a Ritual from a book that is away")
	}
	other := slices.IndexFunc(s.Book, func(id string) bool { return !slices.Contains(s.Prepared, id) })
	for name, err := range map[string]error{
		"prepare":  PrepareSpells(&g.build, 5, s.Prepared[:1]),
		"memorize": MemorizeSpell(&g.build, 5, s.Prepared[0], s.Book[other]),
	} {
		if err == nil || !strings.Contains(err.Error(), "isn't with you") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := CopyFoundSpell(&g.build, 5, spellsOf(s, 1, "", 1)[0], 99, 999); err == nil {
		t.Error("copied into a book that is away")
	}
	drop := s.Cantrips[0]
	var add string
	for _, spell := range WizardSpellList() {
		if spell.Level == 0 && !slices.Contains(s.Cantrips, spell.ID) {
			add = spell.ID
		}
	}
	if err := ReplaceCantrip(&g.build, 5, drop, add); err != nil {
		t.Errorf("a cantrip needs no book: %v", err)
	}
	sheet := g.sheet()
	if reason := ArcaneRecoveryRecoverReason(&g.build, sheet, []int{1}); !strings.Contains(reason, "isn't with you") {
		t.Errorf("Arcane Recovery: %q", reason)
	}
	if !sheet.Spellbook.Away {
		t.Error("the sheet doesn't say the book is away")
	}
}

func TestANewLevelsSpellsWaitForABook(t *testing.T) {
	g, s := bookish(t)
	s.Away = true
	s.Prepared = s.Prepared[:1]
	groups := wizardLevelChoices(&g.build, 6)
	i := slices.IndexFunc(groups, func(c CasterLevelChoice) bool { return c.Verb == "prepare-wizard-spell" })
	// Only the level's own new spells can be prepared without the book.
	if i < 0 || groups[i].Count != 2+evocationSavantCount(6) {
		t.Fatalf("%+v", groups)
	}
	learned := spellsOf(s, 3, "", 2)
	s.learn(learned...)
	if !slices.Equal(s.Unwritten, learned) || slices.Contains(s.Book, learned[0]) || !s.known(learned[0]) {
		t.Fatalf("%+v", s)
	}
	if err := validateWizardSpellbook(6, "", func() *WizardSpellbook { c := s.clone(); c.Prepared = append(c.Prepared, learned[0]); return c }()); err != nil {
		t.Error(err)
	}
	blank := OwnedBook{ID: BlankBookID}
	offer, _ := OfferBook(&g.build, 5, otherItem, bookWizard, blank)
	w, err := PlanBookWork(&g.build, offer, blank, s.Prepared, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyBookWork(&g.build, 6, w, otherItem, blank); err != nil || !sameSpells(s.Book, slices.Concat(s.Prepared, learned)) || len(s.Unwritten) != 0 {
		t.Fatalf("%v %+v", err, s)
	}
}

func TestBookEntriesHaveOneSpelling(t *testing.T) {
	for _, entry := range []string{BookEntry(otherItem, []string{"shield", "sleep"}), BookEntry(otherItem, nil)} {
		item, spells, use, ok := ParseBookWork(entry)
		if !ok || item != otherItem || use == (len(spells) > 0) {
			t.Errorf("%s: %s %v %v %v", entry, item, spells, use, ok)
		}
	}
	for _, entry := range []string{otherItem, otherItem + "=", "=shield", otherItem + "=shield,shield", otherItem + "=Shield", otherItem + "=shield,"} {
		if _, _, _, ok := ParseBookWork(entry); ok {
			t.Errorf("read %q", entry)
		}
	}
}

func TestReadOwnedBook(t *testing.T) {
	for name, c := range map[string]struct {
		item, properties, want string
	}{
		"bought":     {"Book", `{"srd521_item":"` + EquipmentIdentityForSlug("book") + `"}`, BlankBookID},
		"given":      {"Book", `{"srd521_id":"book"}`, BlankBookID},
		"about":      {"Book (history)", `{"srd521_id":"book"}`, ""},
		"spellbook":  {"Spellbook", `{"srd521_id":"spellbook","srd521_wizard_owner":"x"}`, SpellbookID},
		"notes":      {"A singed page", `{"srd521_id":"spell-notes","srd521_book_spells":["shield"]}`, SpellNotesID},
		"a dagger":   {"Dagger", `{"srd521_id":"dagger"}`, ""},
		"unreadable": {"Book", `[]`, ""},
	} {
		if k, ok := ReadOwnedBook(c.item, []byte(c.properties)); k.ID != c.want || ok != (c.want != "") {
			t.Errorf("%s: %+v %v", name, k, ok)
		}
	}
}

func TestWizardBookSpellsReadsNames(t *testing.T) {
	if ids, err := WizardBookSpells([]string{"Shield", "Magic Missile", "shield"}); err != nil || !slices.Equal(ids, []string{"shield", "magic-missile"}) {
		t.Errorf("%v %v", ids, err)
	}
	for _, names := range [][]string{nil, {"Fire Bolt"}, {"Cure Wounds"}, slices.Repeat([]string{"Shield"}, BookSpellsMax+1)} {
		if _, err := WizardBookSpells(names); err == nil {
			t.Errorf("accepted %v", names)
		}
	}
}
