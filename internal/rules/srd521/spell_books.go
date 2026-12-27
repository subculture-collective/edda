package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// A Wizard's books (SRD 5.2.1 PDF pp. 77-79; adapted, see Attribution). The
// sheet keeps what the current spellbook holds and which item it is. The game
// says each time whether that item is with the Wizard (Away). Any other book a
// Wizard wrote, and any text the story gives, keeps its spells on the item.
const (
	// WizardOwnerKey names the Wizard who wrote a spellbook, on the item.
	WizardOwnerKey = "srd521_wizard_owner"
	// BookSpellsKey lists the spells written in an item other than the Wizard's
	// current spellbook. The player sees them only once the character can read
	// them.
	BookSpellsKey = "srd521_book_spells"
	// BookReadersKey lists the characters that cast Identify on another
	// Wizard's spellbook, and so can read it.
	BookReadersKey = "srd521_book_readers"
	// SpellNotesID is a readable text that holds Wizard spells, such as a page
	// of research. SpellbookID is a Wizard's spellbook, and BlankBookID the Book
	// a new one is written in.
	SpellNotesID  = "spell-notes"
	SpellbookID   = spellbookID
	BlankBookID   = "book"
	blankBookName = "Book"
	// BookSpellsMax bounds the spells one found text holds.
	BookSpellsMax = 20
	// bookUse is the EntryID part that makes an own book the current one.
	bookUse = "use"
)

// What a Wizard does with a book. Only WorkFound pays the price of a found
// spell; the others copy the Wizard's own notation.
const (
	WorkNew    = "new"    // a new spellbook from the prepared spells, after a loss
	WorkBackup = "backup" // a copy of the spellbook in a blank Book
	WorkAdd    = "add"    // more spells for an own other book
	WorkWrite  = "write"  // prepared spells the current book lacks
	WorkFound  = "found"  // spells of a found text or another Wizard's book
	WorkSwitch = "use"    // an own other book becomes the current one
)

// known reports a spell the Wizard has written, will write or only prepared.
func (s *WizardSpellbook) known(id string) bool {
	return slices.Contains(s.Book, id) || slices.Contains(s.Unwritten, id) || slices.Contains(s.Remembered, id)
}

// learn adds a spell of a new Wizard level to the book, or keeps it for the
// next book while this one is away.
func (s *WizardSpellbook) learn(ids ...string) {
	if s.Away {
		s.Unwritten = append(slices.Clone(s.Unwritten), ids...)
		return
	}
	s.Book = append(slices.Clone(s.Book), ids...)
}

// readable reports a spell the Wizard can study now.
func (s *WizardSpellbook) readable() []string {
	if s.Away {
		return s.Unwritten
	}
	return s.Book
}

// settle forgets each spell the Wizard only held prepared and no longer does.
func (s *WizardSpellbook) settle() {
	keep := s.alwaysPrepared()
	s.Remembered = slices.DeleteFunc(slices.Clone(s.Remembered), func(id string) bool {
		return !slices.Contains(keep, id) || slices.Contains(s.Book, id) || slices.Contains(s.Unwritten, id)
	})
}

// awayError refuses what a Wizard does by reading its spellbook while the book
// is somewhere else.
func (s *WizardSpellbook) awayError() error {
	if s.Away {
		return fmt.Errorf("your spellbook isn't with you")
	}
	return nil
}

// OwnedBook is the part of an item that says which spells it holds and who can
// read them.
type OwnedBook struct {
	// ID is the item's rules identity: BlankBookID, SpellbookID or
	// SpellNotesID.
	ID     string
	Owner  string
	Spells []string
	// Readers cast Identify on it.
	Readers []string
}

// ReadOwnedBook reads the book an item is, or reports false. A Book with a
// subject in its name is a written one, so no spellbook is made from it.
func ReadOwnedBook(name string, properties []byte) (OwnedBook, bool) {
	var data struct {
		ID      string   `json:"srd521_id"`
		Item    string   `json:"srd521_item"`
		Owner   string   `json:"srd521_wizard_owner"`
		Spells  []string `json:"srd521_book_spells"`
		Readers []string `json:"srd521_book_readers"`
	}
	if json.Unmarshal(properties, &data) != nil {
		return OwnedBook{}, false
	}
	switch {
	case name == blankBookName && (data.ID == BlankBookID || data.Item == EquipmentIdentityForSlug(BlankBookID)):
		return OwnedBook{ID: BlankBookID}, true
	case data.ID == SpellbookID || data.ID == SpellNotesID:
		return OwnedBook{ID: data.ID, Owner: data.Owner, Spells: data.Spells, Readers: data.Readers}, true
	}
	return OwnedBook{}, false
}

// SpellNames names the spells written in a book.
func (k OwnedBook) SpellNames() []string {
	var out []string
	for _, id := range k.Spells {
		if spell, ok := WizardListSpell(id); ok {
			out = append(out, spell.Name)
		}
	}
	return out
}

// ReadableBy reports that the character can read the spells in the book: its
// own, one it cast Identify on, or notes anyone can read.
func (k OwnedBook) ReadableBy(character string) bool {
	return k.ID == SpellNotesID || k.ID == SpellbookID && (k.Owner == character || slices.Contains(k.Readers, character))
}

// BookSpell is one spell a Wizard can write, with its time and price.
type BookSpell struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Level   int    `json:"level"`
	Hours   int    `json:"hours"`
	PriceCP int64  `json:"price_cp"`
}

// BookOffer is what a Wizard can do with one book it carries.
type BookOffer struct {
	// Work is one of the Work constants, or empty when no spell can be written.
	Work   string      `json:"work,omitempty"`
	Spells []BookSpell `json:"spells,omitempty"`
	// Use reports an own other book the Wizard can make its spellbook.
	Use bool `json:"use,omitempty"`
	// Holds names the spells of a book the Wizard can read.
	Holds []string `json:"holds,omitempty"`
	// Reason says why nothing can be written.
	Reason string `json:"reason,omitempty"`
}

// OfferBook says what the Wizard can do with a book it carries. item is the
// item's ID and character the Wizard's.
func OfferBook(b *Build, level int, item, character string, k OwnedBook) (*BookOffer, error) {
	s, err := wizardSpellbook(b, level)
	if err != nil || b.Multiclass != nil {
		return nil, fmt.Errorf("only a Wizard writes a spellbook")
	}
	level = b.LevelIn("wizard", level)
	price := func(ids []string, found bool) []BookSpell {
		var out []BookSpell
		for _, id := range ids {
			spell, ok := WizardListSpell(id)
			if !ok || spell.Level < 1 || slices.ContainsFunc(out, func(o BookSpell) bool { return o.ID == id }) {
				continue
			}
			hours, gold := CopyOwnSpellCost(spell.Level)
			if found {
				hours, gold = CopyFoundSpellCost(spell.Level)
			}
			out = append(out, BookSpell{id, spell.Name, spell.Level, hours, int64(gold) * 100})
		}
		slices.SortStableFunc(out, func(a, b BookSpell) int { return a.Level - b.Level })
		return out
	}
	names := func(ids []string) []string {
		out := []string{}
		for _, o := range price(ids, false) {
			out = append(out, o.Name)
		}
		return out
	}
	without := func(ids, held []string) []string {
		return slices.DeleteFunc(slices.Clone(ids), func(id string) bool { return slices.Contains(held, id) })
	}
	offer := &BookOffer{}
	refuse := func(reason string) (*BookOffer, error) {
		offer.Reason = reason
		return offer, nil
	}
	switch {
	case k.ID == BlankBookID && s.Away:
		if offer.Spells = price(s.alwaysPrepared(), false); len(offer.Spells) == 0 {
			return refuse("You have no Wizard spell prepared to write in a new spellbook.")
		}
		offer.Work = WorkNew
	case k.ID == BlankBookID:
		offer.Work, offer.Spells = WorkBackup, price(s.Book, false)
	case s.Item != "" && s.Item == item:
		offer.Holds = names(s.Book)
		if offer.Spells = price(s.Remembered, false); len(offer.Spells) == 0 {
			return refuse("Your spellbook holds every spell you know.")
		}
		offer.Work = WorkWrite
	case k.ID == SpellbookID && k.Owner == character:
		if len(k.Spells) == 0 {
			return refuse("This book holds no spells.")
		}
		offer.Holds, offer.Use = names(k.Spells), true
		if s.Away {
			return refuse("Make it your spellbook before you write in it.")
		}
		if offer.Spells = price(without(s.Book, k.Spells), false); len(offer.Spells) == 0 {
			return refuse("It already holds every spell of your spellbook.")
		}
		offer.Work = WorkAdd
	case !k.ReadableBy(character):
		return refuse("Only its owner can read a Wizard's spellbook, or someone who casts Identify on it.")
	default:
		offer.Holds = names(k.Spells)
		if s.Away {
			return refuse("Your spellbook isn't with you, so you can't copy a spell into it.")
		}
		highest := highestSlotLevel(level)
		offer.Spells = slices.DeleteFunc(price(without(k.Spells, s.Book), true), func(o BookSpell) bool { return o.Level > highest })
		if len(offer.Spells) == 0 {
			return refuse("It holds no Wizard spell that your spellbook lacks and you can prepare.")
		}
		offer.Work = WorkFound
	}
	return offer, nil
}

// BookWork is one chosen piece of work with a book.
type BookWork struct {
	Work    string      `json:"work"`
	Spells  []BookSpell `json:"spells,omitempty"`
	Hours   int         `json:"hours"`
	PriceCP int64       `json:"price_cp"`
	// Lacks names the prepared spells a book that becomes current doesn't hold.
	Lacks []string `json:"lacks,omitempty"`
}

// BookWorkReceipt is the public account of finished work with a book.
type BookWorkReceipt struct {
	BookWork
	// TimeFrom and TimeAfter are campaign seconds.
	TimeFrom  int `json:"time_before"`
	TimeAfter int `json:"time_after"`
	// Expired is a spell whose Concentration ended meanwhile.
	Expired string `json:"expired,omitempty"`
}

// ParseBookWork splits a "spellbook-copy" EntryID for a book into the item and
// the chosen spells, or bookUse. A Spell Scroll's entry is the item alone.
func ParseBookWork(entry string) (item string, spells []string, use, ok bool) {
	item, chosen, found := strings.Cut(entry, "=")
	if !found || item == "" || chosen == "" {
		return "", nil, false, false
	}
	if chosen == bookUse {
		return item, nil, true, true
	}
	spells = strings.Split(chosen, ",")
	for i, id := range spells {
		if !spellIDPattern.MatchString(id) || slices.Contains(spells[:i], id) {
			return "", nil, false, false
		}
	}
	return item, spells, false, true
}

// BookEntry writes the EntryID of work with a book: the chosen spells, or none
// to make it the current spellbook.
func BookEntry(item string, spells []string) string {
	if len(spells) == 0 {
		return item + "=" + bookUse
	}
	return item + "=" + strings.Join(spells, ",")
}

// PlanBookWork prices the chosen spells of an offer, or takes the book into
// use. It changes nothing.
func PlanBookWork(b *Build, offer *BookOffer, k OwnedBook, spells []string, use bool) (*BookWork, error) {
	if use {
		if !offer.Use {
			return nil, fmt.Errorf("only another spellbook of your own can become your spellbook")
		}
		w := &BookWork{Work: WorkSwitch}
		for _, id := range b.Features.Spellbook.alwaysPrepared() {
			if spell, ok := WizardListSpell(id); ok && !slices.Contains(k.Spells, id) {
				w.Lacks = append(w.Lacks, spell.Name)
			}
		}
		return w, nil
	}
	if offer.Work == "" {
		return nil, fmt.Errorf("%s", strings.TrimSuffix(offer.Reason, "."))
	}
	w := &BookWork{Work: offer.Work}
	for _, o := range offer.Spells {
		if slices.Contains(spells, o.ID) {
			w.Spells = append(w.Spells, o)
			w.Hours += o.Hours
			w.PriceCP += o.PriceCP
		}
	}
	if len(w.Spells) == 0 || len(w.Spells) != len(spells) {
		return nil, fmt.Errorf("choose spells that can be written")
	}
	return w, nil
}

// IDs lists the spells of the work.
func (w *BookWork) IDs() []string {
	var out []string
	for _, o := range w.Spells {
		out = append(out, o.ID)
	}
	return out
}

// ApplyBookWork changes the Wizard's saved spellbook as the work with a book is
// done. item is the book that is or becomes the current one: the new item for
// WorkNew. It returns the spells the previous current book holds when another
// takes its place, and the spells the worked item holds otherwise.
func ApplyBookWork(b *Build, level int, w *BookWork, item string, k OwnedBook) (previous, holds []string, err error) {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return nil, nil, err
	}
	level = b.LevelIn("wizard", level)
	next := s.clone()
	// replace puts another book in the current one's place.
	replace := func(pages []string) {
		previous = slices.Clone(s.Book)
		// Spells of a level gained meanwhile join the first book at hand.
		next.Item, next.Away = item, false
		next.Book = slices.Concat(pages, slices.DeleteFunc(slices.Clone(s.Unwritten), func(id string) bool { return slices.Contains(pages, id) }))
		next.Unwritten, next.Remembered = nil, s.alwaysPrepared()
	}
	switch w.Work {
	case WorkNew:
		replace(w.IDs())
	case WorkSwitch:
		replace(k.Spells)
	case WorkBackup, WorkAdd:
		holds = append(slices.Clone(k.Spells), w.IDs()...)
	case WorkWrite, WorkFound:
		next.Book = append(next.Book, w.IDs()...)
	default:
		return nil, nil, fmt.Errorf("unknown work with a book")
	}
	next.settle()
	if err := validateWizardSpellbook(level, b.subclassOf("wizard"), next); err != nil {
		return nil, nil, err
	}
	*s = *next
	return previous, holds, nil
}

// SpellbookWorkSources are the rules that writing in a book applies.
func SpellbookWorkSources() []string { return []string{wizardSpellcastingSource} }

// WizardBookSpells resolves the names of Wizard spells of level 1 or higher to
// their IDs, for a text the story gives.
func WizardBookSpells(names []string) ([]string, error) {
	if len(names) == 0 || len(names) > BookSpellsMax {
		return nil, fmt.Errorf("name 1 to %d Wizard spells", BookSpellsMax)
	}
	fold := func(text string) string {
		return strings.Join(strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }), "-")
	}
	var out []string
	for _, name := range names {
		i := slices.IndexFunc(WizardSpellList(), func(s WizardSpell) bool {
			return s.Level > 0 && (s.ID == fold(name) || fold(s.Name) == fold(name))
		})
		if i < 0 {
			return nil, fmt.Errorf("%q isn't a Wizard spell of level 1 or higher", name)
		}
		if id := WizardSpellList()[i].ID; !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out, nil
}
