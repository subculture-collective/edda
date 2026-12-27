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
	if b == nil || b.Features == nil || !b.Is("wizard") || b.Features.Spellbook == nil || level < 1 || level > 20 {
		return nil, fmt.Errorf("a Wizard is required")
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

// PrepareSpells replaces the Wizard's prepared spells. Each must be a distinct
// level 1 or higher spell of the own book, of a level the Wizard's own slots
// reach, within the table's count. The Signature spells are always prepared and
// are not part of the list. An invalid list changes nothing.
func PrepareSpells(b *Build, level int, ids []string) error {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return err
	}
	if err := s.awayError(); err != nil {
		return err
	}
	next := s.clone()
	next.Prepared = slices.Clone(ids)
	if err := validateWizardSpellbook(level, b.subclassOf("wizard"), next); err != nil {
		return err
	}
	s.Prepared = next.Prepared
	s.settle()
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
	if err := validateWizardSpellbook(level, b.subclassOf("wizard"), next); err != nil {
		return err
	}
	s.Signature = next.Signature
	return nil
}

// ChooseEvocationSavant adds the Evocation Savant spells earned with the
// Wizard's own new spell-slot levels. At level 3 it adds two spells of level 2
// or less; later new slot levels add one, up to that new slot level. They cost
// neither time nor gold, and are not prepared.
func ChooseEvocationSavant(b *Build, level int, ids []string) error {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return err
	}
	want := evocationSavantCount(level)
	need := savantSpells
	if level >= 5 && level <= 17 && level%2 == 1 && len(s.Savant) == want-1 {
		need = 1
	} else if level != savantLevelMin || len(s.Savant) != 0 {
		return fmt.Errorf("choose Evocation Savant spells only when this Wizard gains a new spell-slot level")
	}
	if b.subclassOf("wizard") != Evoker || want == 0 || len(ids) != need {
		return fmt.Errorf("choose the Evocation Savant spells earned at Wizard level %d", level)
	}
	next := s.clone()
	for _, id := range ids {
		if next.known(id) {
			return fmt.Errorf("%q is already in the book", id)
		}
		next.learn(id)
	}
	next.Savant = append(slices.Clone(next.Savant), ids...)
	if err := validateWizardSpellbook(level, b.subclassOf("wizard"), next); err != nil {
		return err
	}
	*s = *next
	return nil
}

// evocationSavantCount is the cumulative number of free spells the Evoker has
// earned: two with its level 2 slots at Wizard 3, then one with each new own
// spell-slot level. Multiclass slots never count here.
func evocationSavantCount(level int) int {
	if level < savantLevelMin {
		return 0
	}
	return highestSlotLevel(level)
}

// validateSignatureAndSavant checks the saved Signature and Savant spells.
func validateSignatureAndSavant(level int, subclass string, s *WizardSpellbook, known, prepared map[string]bool) error {
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("invalid Wizard spellbook: "+format, args...)
	}
	if len(s.Signature) != 0 {
		if level < SignatureLevelMin || len(s.Signature) != 2 {
			return invalid("two Signature Spells come at Wizard level %d", SignatureLevelMin)
		}
		for i, id := range s.Signature {
			if spell, _ := WizardListSpell(id); !known[id] || spell.Level != SignatureSpellLevel || slices.Contains(s.Signature[:i], id) || prepared[id] {
				return invalid("Signature Spell %q is not a distinct level %d book spell outside the prepared list", id, SignatureSpellLevel)
			}
		}
	}
	if len(s.Savant) != 0 {
		if subclass != Evoker || level < savantLevelMin || (len(s.Savant) != savantSpells && len(s.Savant) != evocationSavantCount(level)) {
			return invalid("Evocation Savant records are an initial pair or all spells earned through Wizard level %d", level)
		}
		// A Savant spell stays on record after a lost book (#1772) leaves it
		// out of the book, so the choice is not given again.
		for i, id := range s.Savant {
			maxLevel := max(savantSpellMaxLevel, i+1)
			if spell, _ := WizardListSpell(id); spell.School != "evocation" || spell.Level < 1 || spell.Level > maxLevel || slices.Contains(s.Savant[:i], id) {
				return invalid("Evocation Savant spell %q is not a distinct Evocation spell of level %d or less", id, maxLevel)
			}
		}
	}
	if len(s.Mastery) != 0 {
		if level < MasteryLevelMin || len(s.Mastery) != 2 {
			return invalid("Spell Mastery comes at Wizard level %d with two spells", MasteryLevelMin)
		}
		for i, id := range s.Mastery {
			spell, _ := WizardListSpell(id)
			if !known[id] || spell.Level != i+1 || spell.CastingTime != "action" || prepared[id] {
				return invalid("Spell Mastery spell %q is not a level %d book spell cast as an Action, outside the prepared list", id, i+1)
			}
		}
	}
	return nil
}
