package srd521

import (
	"fmt"
	"slices"
)

// Wizard spellbook rules on the isolated fixture (SRD 5.2.1 PDF pp. 77-82;
// adapted, see Attribution): the initial book, copying a spell from the own
// book, preparation, Signature Spells selection and the Evoker's free
// Evocation spells. They change the saved spellbook only. Casting, Spell
// Mastery and Signature Spell casting are not played.
const (
	// InitialBookSize is the level 1 spells a first-level Wizard's book holds.
	InitialBookSize = 6
	// SignatureSpellLevel is the one spell level Signature Spells accepts, and
	// SignatureLevelMin the Wizard level that gives them.
	SignatureSpellLevel = 3
	SignatureLevelMin   = 20
	savantLevelMin      = 3
	// MasteryLevelMin is the Wizard level of Spell Mastery.
	MasteryLevelMin = 18
	// MemorizeLevelMin is the Wizard level of Memorize Spell.
	MemorizeLevelMin    = 5
	savantSpellMaxLevel = 2
	savantSpells        = 2
	// CopyHoursPerLevel and CopyGoldPerLevel are the time and gold to copy one
	// spell of the own book into another book, for each spell level.
	CopyHoursPerLevel = 1
	CopyGoldPerLevel  = 10
)

// WizardBookRecommendations are the six spells the source suggests for a first
// book. They are optional.
var WizardBookRecommendations = []string{"detect-magic", "feather-fall", "mage-armor", "magic-missile", "sleep", "thunderwave"}

// InitialSpellbook builds a first-level Wizard's spellbook: its three
// cantrips and six distinct level 1 Wizard spells. Nothing is prepared and the
// recommendations are not required.
func InitialSpellbook(cantrips, book []string) (*WizardSpellbook, error) {
	if len(book) != InitialBookSize {
		return nil, fmt.Errorf("a first Wizard book holds exactly %d level 1 spells", InitialBookSize)
	}
	for _, id := range book {
		if spell, ok := WizardListSpell(id); !ok || spell.Level != 1 {
			return nil, fmt.Errorf("book spell %q is not a level 1 Wizard spell", id)
		}
	}
	s := &WizardSpellbook{Cantrips: slices.Clone(cantrips), Book: slices.Clone(book)}
	if err := validateWizardSpellbook(1, "", s); err != nil {
		return nil, err
	}
	return s, nil
}

func wizardSpellbook(b *Build, level int) (*WizardSpellbook, error) {
	if b == nil || b.Features == nil || b.Class != "wizard" || b.Features.Spellbook == nil || level < 1 || level > 20 {
		return nil, fmt.Errorf("the isolated Wizard fixture is required")
	}
	return b.Features.Spellbook, nil
}

// SpellCopy is the public account of copying a spell of the own book.
type SpellCopy struct {
	Spell string `json:"spell"`
	Hours int    `json:"hours"`
	Gold  int    `json:"gold"`
	// SourceIDs name the rule applied.
	SourceIDs []string `json:"source_ids"`
}

// CopyOwnSpellCost is the time and gold to copy a spell of spellLevel from the
// own book into another book.
func CopyOwnSpellCost(spellLevel int) (hours, gold int) {
	return spellLevel * CopyHoursPerLevel, spellLevel * CopyGoldPerLevel
}

// CopyOwnSpell prices copying a spell the Wizard's own book holds into another
// book, for example a backup. The offered hours and gold must cover the price.
// A spell the book does not hold is found text, not own notation, and is
// refused. It changes nothing: the copy lives in the other book.
func CopyOwnSpell(b *Build, level int, spell string, hours, gold int) (*SpellCopy, error) {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return nil, err
	}
	entry, ok := WizardListSpell(spell)
	if !ok || !slices.Contains(s.Book, spell) {
		return nil, fmt.Errorf("only a spell of your own book is copied this way")
	}
	needHours, needGold := CopyOwnSpellCost(entry.Level)
	if hours < needHours || gold < needGold {
		return nil, fmt.Errorf("copying a level %d spell takes %d hours and %d GP", entry.Level, needHours, needGold)
	}
	return &SpellCopy{Spell: spell, Hours: needHours, Gold: needGold, SourceIDs: []string{wizardSpellcastingSource}}, nil
}

// PrepareSpells replaces the Wizard's prepared spells. Each must be a distinct
// level 1 or higher spell of the own book, of a level the Wizard's own slots
// reach, within the table's count. The Signature spells are always prepared and
// are not part of the list. An invalid list changes nothing.
func PrepareSpells(b *Build, level int, ids []string) error {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return err
	}
	next := s.clone()
	next.Prepared = slices.Clone(ids)
	if err := validateWizardSpellbook(level, b.Features.Subclass, next); err != nil {
		return err
	}
	s.Prepared = next.Prepared
	return nil
}

// ChooseSignatureSpells records the level 20 Wizard's two distinct level 3
// spells of its own book, always prepared and outside the prepared count. It
// can be done once.
func ChooseSignatureSpells(b *Build, level int, ids []string) error {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return err
	}
	if len(s.Signature) != 0 || len(ids) != 2 {
		return fmt.Errorf("choose two Signature Spells, once")
	}
	next := s.clone()
	next.Signature = slices.Clone(ids)
	if err := validateWizardSpellbook(level, b.Features.Subclass, next); err != nil {
		return err
	}
	s.Signature = next.Signature
	return nil
}

// ChooseEvocationSavant adds two Wizard Evocation spells of level 2 or less to
// the Evoker's book at no time or gold cost. It prepares neither and can be
// done once.
func ChooseEvocationSavant(b *Build, level int, ids []string) error {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return err
	}
	if b.Features.Subclass != Evoker || len(s.Savant) != 0 || len(ids) != savantSpells {
		return fmt.Errorf("an Evoker chooses two Evocation spells, once")
	}
	next := s.clone()
	for _, id := range ids {
		if slices.Contains(next.Book, id) {
			return fmt.Errorf("%q is already in the book", id)
		}
		next.Book = append(next.Book, id)
	}
	next.Savant = slices.Clone(ids)
	if err := validateWizardSpellbook(level, b.Features.Subclass, next); err != nil {
		return err
	}
	*s = *next
	return nil
}

// validateSignatureAndSavant checks the saved Signature and Savant spells.
func validateSignatureAndSavant(level int, subclass string, s *WizardSpellbook, inBook, prepared map[string]bool) error {
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("invalid Wizard spellbook: "+format, args...)
	}
	if len(s.Signature) != 0 {
		if level < SignatureLevelMin || len(s.Signature) != 2 {
			return invalid("two Signature Spells come at Wizard level %d", SignatureLevelMin)
		}
		for i, id := range s.Signature {
			if spell, _ := WizardListSpell(id); !inBook[id] || spell.Level != SignatureSpellLevel || slices.Contains(s.Signature[:i], id) || prepared[id] {
				return invalid("Signature Spell %q is not a distinct level %d book spell outside the prepared list", id, SignatureSpellLevel)
			}
		}
	}
	if len(s.Savant) != 0 {
		if subclass != Evoker || level < savantLevelMin || len(s.Savant) != savantSpells {
			return invalid("Evocation Savant gives two spells to an Evoker of level %d or more", savantLevelMin)
		}
		// A Savant spell stays on record after a lost book (#1772) leaves it
		// out of the book, so the choice is not given again.
		for i, id := range s.Savant {
			if spell, _ := WizardListSpell(id); spell.School != "evocation" || spell.Level < 1 || spell.Level > savantSpellMaxLevel || slices.Contains(s.Savant[:i], id) {
				return invalid("Evocation Savant spell %q is not a distinct Evocation spell of level %d or less", id, savantSpellMaxLevel)
			}
		}
	}
	if len(s.Mastery) != 0 {
		if level < MasteryLevelMin || len(s.Mastery) != 2 {
			return invalid("Spell Mastery comes at Wizard level %d with two spells", MasteryLevelMin)
		}
		for i, id := range s.Mastery {
			spell, _ := WizardListSpell(id)
			if !inBook[id] || spell.Level != i+1 || spell.CastingTime != "action" || prepared[id] {
				return invalid("Spell Mastery spell %q is not a level %d book spell cast as an Action, outside the prepared list", id, i+1)
			}
		}
	}
	return nil
}
