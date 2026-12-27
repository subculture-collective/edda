package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// One with Shadows, Gift of the Depths, Gift of the Protectors and the Book of
// Shadows' conjuring (SRD 5.2.1 PDF pp. 73-74; adapted, see Attribution). Each
// is a saved choice of a Warlock that hooks into a system Edda
// already plays: the light ruling and the Invisibility spell (One with
// Shadows), Water Breathing and the Speed on the sheet (Gift of the Depths),
// the Pact of the Tome's book and the 0 Hit Points rules (Gift of the
// Protectors). Nothing here adds class creation or production eligibility.
const (
	FeatureOneWithShadows      = "one-with-shadows"
	FeatureGiftOfTheDepths     = "gift-of-the-depths"
	FeatureGiftOfTheProtectors = "gift-of-the-protectors"

	// CohortOneShadows casts Invisibility on yourself without a slot (One with
	// Shadows); CohortDepths casts Water Breathing without a slot (Gift of the
	// Depths).
	CohortOneShadows = "one-with-shadows"
	CohortDepths     = "depths"

	// WarlockBookAction is the action that writes a name on the page of the
	// Book of Shadows or erases one. Its entry is "write" with the writer as the
	// target, "write/<id>" or "erase/<id>".
	WarlockBookAction = "warlock-book"
	BookWrite         = "write"
	BookErase         = "erase"

	// BookWriteFeet is how near the book its writer is.
	BookWriteFeet = 5

	// ZeroHPProtectors is the 0 HP event Gift of the Protectors replaces a
	// drop with.
	ZeroHPProtectors = "gift-of-the-protectors"

	// OneWithShadowsLevel, GiftOfTheDepthsLevel and GiftOfTheProtectorsLevel
	// are the Warlock levels the invocations need.
	OneWithShadowsLevel      = 5
	GiftOfTheDepthsLevel     = 5
	GiftOfTheProtectorsLevel = 9

	oneWithShadowsSource      = prefix + "warlock/invocations/one-with-shadows"
	giftOfTheDepthsSource     = prefix + "warlock/invocations/gift-of-the-depths"
	giftOfTheProtectorsSource = prefix + "warlock/invocations/gift-of-the-protectors"

	// restBook is the part of a Short or Long Rest entry that conjures the
	// Book of Shadows as the rest finishes: "+book=<c1>,<c2>,<c3>:<r1>,<r2>".
	// It comes after the rest's own entry and before Fiendish Resilience's
	// choice.
	restBook = "+book="
)

// OneWithShadowsReason names why the Warlock can't cast Invisibility on itself
// for free now, or "": it needs a ruled Dim Light or Darkness at its own space.
// A space the ruling doesn't name has unknown light and gets nothing.
func OneWithShadowsReason(light string, ruled bool) string {
	switch {
	case !ruled:
		return "One with Shadows needs a ruled Dim Light or Darkness at your space; the light there is not ruled."
	case !InShadow(light):
		return "One with Shadows works only in Dim Light or Darkness; your space is in Bright Light."
	}
	return ""
}

// GiftOfTheDepthsSpeed is the Swim Speed the invocation gives: the Speed itself.
func GiftOfTheDepthsSpeed(speed int) int { return speed }

// invocationHeld reports a saved invocation by its ID, whatever its choice.
func invocationHeld(invocations []string, id string) bool {
	return slices.ContainsFunc(invocations, func(have string) bool { return invocationID(have) == id })
}

// BookPresent reports a Warlock whose Book of Shadows is in its hand: it chose
// the Pact of the Tome and the book has not disappeared.
func BookPresent(b *Build) bool {
	_, ok := warlockTome(b)
	return ok
}

// BookCapacity is how many names the page of Gift of the Protectors holds: the
// Charisma modifier, at least one.
func BookCapacity(sheet *CharacterSheet) int {
	return max(1, sheet.Abilities["charisma"].Modifier.Value)
}

// BookReceipt is the public account of one conjuring of the Book of Shadows:
// the spells of the book that disappeared, those of the new one and the names
// the old page took with it.
type BookReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Before       []string `json:"before"`
	After        []string `json:"after"`
	// WasGone says the old book had already disappeared when its Warlock died.
	WasGone      bool     `json:"was_gone,omitempty"`
	NamesCleared int      `json:"names_cleared"`
	SourceIDs    []string `json:"source_ids"`
}

// SplitRestBook cuts the conjuring off a Short or Long Rest entry, returning
// the rest of the entry and its spell choice ("" for none). A choice that is
// empty, has no colon or two, or holds anything but spell IDs is not read.
func SplitRestBook(entry string) (rest, spec string, ok bool) {
	rest, spec, found := strings.Cut(entry, restBook)
	if !found {
		return entry, "", true
	}
	if spec == "" || strings.Count(spec, ":") != 1 || strings.ContainsAny(spec, "+= >") {
		return "", "", false
	}
	return rest, spec, true
}

// RestBookEntry adds a conjuring to a rest entry; "" conjures nothing.
func RestBookEntry(entry, spec string) string {
	if spec == "" {
		return entry
	}
	return entry + restBook + spec
}

// bookInvocation is the Pact of the Tome entry a conjuring's spells name:
// "<c1>,<c2>,<c3>:<r1>,<r2>" becomes "pact-of-the-tome:<c1>,<c2>,<c3>+<r1>,<r2>".
func bookInvocation(spec string) string {
	cantrips, rituals, _ := strings.Cut(spec, ":")
	return FeaturePactOfTheTome + ":" + cantrips + "+" + rituals
}

// RestBookReason names why a rest entry's conjuring would be refused, or "". It
// changes nothing. The conjuring happens as a Short or Long Rest finishes, so
// it needs the Pact of the Tome, and its three cantrips and two level 1
// Rituals follow the same rules as the first book's.
func RestBookReason(b *Build, entry string) string {
	_, spec, ok := SplitRestBook(entry)
	switch {
	case !ok:
		return "Conjuring the Book of Shadows names three cantrips, a colon and two level 1 Ritual spells."
	case spec == "":
		return ""
	case b == nil || b.Features == nil || b.Class != "warlock" || !invocationHeld(b.Features.Invocations, FeaturePactOfTheTome):
		return "The Book of Shadows needs the Pact of the Tome invocation."
	}
	t, _ := parseTome(bookInvocation(spec))
	return tomeReason(b, t)
}

// ConjureBook replaces the Warlock's Book of Shadows with a new one as a Short
// or Long Rest finishes. The old book disappears with its page: a new page
// appears, so every name is gone. The new book is in hand even if the old one
// had disappeared at death. The caller must have run RestBookReason.
func ConjureBook(b *Build, spec string) (*BookReceipt, error) {
	if reason := RestBookReason(b, restBook+spec); reason != "" {
		return nil, fmt.Errorf("Pact of the Tome refused: %s", reason)
	}
	f := b.Features
	i := slices.IndexFunc(f.Invocations, func(have string) bool { return invocationID(have) == FeaturePactOfTheTome })
	old, _ := parseTome(f.Invocations[i])
	next, _ := parseTome(bookInvocation(spec))
	r := &BookReceipt{RulesVersion: "srd-5.2.1", Before: append(slices.Clone(old.Cantrips), old.Rituals...), After: append(slices.Clone(next.Cantrips), next.Rituals...), WasGone: f.BookGone != 0, NamesCleared: len(f.BookNames), SourceIDs: []string{pactOfTheTomeSource}}
	f.Invocations[i] = bookInvocation(spec)
	f.BookGone, f.BookNames = 0, nil
	return r, nil
}

// BookPageReceipt is the public account of one name written on or erased from
// the page of the Book of Shadows.
type BookPageReceipt struct {
	RulesVersion string `json:"rules_version"`
	Action       string `json:"action"`
	CharacterID  string `json:"character_id"`
	// Name says whose name it is: "your name" or "Mara's name".
	Name      string   `json:"name,omitempty"`
	Names     []string `json:"names"`
	Capacity  int      `json:"capacity"`
	SourceIDs []string `json:"source_ids"`
}

// WritesItsName reports a creature that can write its name: it has a language of its
// own, and doesn't only understand one.
func (m Monster) WritesItsName() bool {
	return slices.ContainsFunc(m.Languages, func(l string) bool { return !strings.Contains(strings.ToLower(l), "understands") })
}

// ParseBookEntry reads "write", "write/<id>" or "erase/<id>".
func ParseBookEntry(entry string) (action, character string, ok bool) {
	if entry == BookWrite {
		return BookWrite, "", true
	}
	action, character, found := strings.Cut(entry, "/")
	return action, character, found && (action == BookWrite || action == BookErase) && character != "" && !strings.Contains(character, "/")
}

// BookPageReason names why the name can't be written on or erased from the
// page, or "". Writing needs a free line on the page; erasing needs the name to be
// there. The caller decides who may write.
func BookPageReason(b *Build, sheet *CharacterSheet, entry string) string {
	action, character, ok := ParseBookEntry(entry)
	switch {
	case !ok:
		return "Choose who writes on the page, or a name to erase from it."
	case !HasFeature(sheet, FeatureGiftOfTheProtectors):
		return "Gift of the Protectors needs a Warlock of level 9 or higher that chose it."
	case !BookPresent(b):
		return "Your Book of Shadows has disappeared; conjure another as a Short or Long Rest finishes."
	}
	names := b.Features.BookNames
	switch {
	case action == BookWrite && slices.Contains(names, character):
		return "That name is already on the page."
	case action == BookWrite && len(names) >= BookCapacity(sheet):
		return fmt.Sprintf("The page holds %d name(s) and is full; erase one first.", BookCapacity(sheet))
	case action == BookErase && !slices.Contains(names, character):
		return "That name is not on the page."
	}
	return ""
}

// ApplyBookPage writes a name on the page or erases one. It changes only b.
func ApplyBookPage(b *Build, sheet *CharacterSheet, entry string) (*BookPageReceipt, error) {
	reason := BookPageReason(b, sheet, entry)
	action, character, _ := ParseBookEntry(entry)
	if reason == "" && character == "" {
		reason = "nobody writes"
	}
	if reason != "" {
		return nil, fmt.Errorf("Gift of the Protectors unavailable: %s", reason)
	}
	f := b.Features
	if action == BookWrite {
		f.BookNames = append(f.BookNames, character)
	} else {
		f.BookNames = slices.DeleteFunc(f.BookNames, func(name string) bool { return name == character })
		if len(f.BookNames) == 0 {
			f.BookNames = nil
		}
	}
	return &BookPageReceipt{RulesVersion: "srd-5.2.1", Action: action, CharacterID: character, Names: slices.Clone(f.BookNames), Capacity: BookCapacity(sheet), SourceIDs: []string{giftOfTheProtectorsSource, pactOfTheTomeSource}}, nil
}

// ProtectorsReason names why the page does not rescue the character now, or
// "": the Warlock holds Gift of the Protectors with its book in hand, the
// character's name is on the page and no creature has been rescued since the
// last Long Rest. The caller decides that the character dropped to 0 Hit
// Points without dying outright, from Hit Points rather than Temporary Hit
// Points.
func ProtectorsReason(b *Build, character string) string {
	switch {
	case b == nil || b.Features == nil || b.Class != "warlock" || !invocationHeld(b.Features.Invocations, FeatureGiftOfTheProtectors):
		return "Gift of the Protectors needs a Warlock that chose it."
	case !BookPresent(b):
		return "The Book of Shadows has disappeared."
	case !slices.Contains(b.Features.BookNames, character):
		return "That creature's name is not on the page."
	case b.Features.ProtectorsSpent > 0:
		return "The page already rescued a creature since your last Long Rest."
	}
	return ""
}

// ProtectorsDrop is the 0 HP receipt the rescue replaces a drop with: the
// creature drops to 1 Hit Point instead and is not Unconscious.
func ProtectorsDrop(zero *ZeroHPReceipt) *ZeroHPReceipt {
	out := *zero
	out.Event, out.Outcome, out.HPAfter, out.After = ZeroHPProtectors, "protected", 1, zero.Before
	out.SourceIDs = append(slices.Clone(zero.SourceIDs), giftOfTheProtectorsSource)
	out.Reason = "Gift of the Protectors: its name is on the page of a Book of Shadows, so instead of dropping to 0 HP it drops to 1 HP. No creature can benefit from the page again until its Warlock finishes a Long Rest."
	return &out
}

// validateBook checks the saved Book of Shadows state: a book disappears only
// with its Pact of the Tome and names stand only on Gift of the Protectors'
// page in a book in hand, each once.
func validateBook(f *FeatureFixture) error {
	if f.BookGone < 0 || f.BookGone > 1 || (f.BookGone == 1 && !invocationHeld(f.Invocations, FeaturePactOfTheTome)) {
		return fmt.Errorf("invalid Book of Shadows state")
	}
	if len(f.BookNames) > 0 && (f.BookGone != 0 || !invocationHeld(f.Invocations, FeatureGiftOfTheProtectors)) {
		return fmt.Errorf("names on the page need Gift of the Protectors and a Book of Shadows in hand")
	}
	for i, name := range f.BookNames {
		if name == "" || slices.Contains(f.BookNames[:i], name) {
			return fmt.Errorf("invalid name on the page")
		}
	}
	return nil
}

// applyRestBook conjures the rest's Book of Shadows on a rest that finished
// and records it on the receipt.
func applyRestBook(b *Build, spec string, r *EffectReceipt) error {
	if spec == "" {
		return nil
	}
	book, err := ConjureBook(b, spec)
	if err != nil {
		return err
	}
	r.Book = book
	r.SourceIDs = append(r.SourceIDs, book.SourceIDs...)
	r.Reason += fmt.Sprintf(" Book of Shadows: a new book appears in your hand with %s; the old one disappears", strings.Join(book.After, ", "))
	if book.NamesCleared > 0 {
		r.Reason += fmt.Sprintf(" with its %d name(s)", book.NamesCleared)
	}
	r.Reason += "."
	return nil
}
