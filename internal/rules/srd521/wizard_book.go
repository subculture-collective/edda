package srd521

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Wizard spellbook rules on the isolated fixture, part two (SRD 5.2.1 PDF pp.
// 77-79; adapted, see Attribution): copying a found spell, replacing a lost
// book, Spell Mastery selection, and what a finished Long Rest lets the Wizard
// change. They change the saved spellbook only. Casting is not played.
const (
	// FoundHoursPerLevel and FoundGoldPerLevel are the time and gold to decipher
	// and copy one found spell into the own book, for each spell level.
	FoundHoursPerLevel = 2
	FoundGoldPerLevel  = 50
	// LostBookHoursPerLevel and LostBookGoldPerLevel price copying one prepared
	// spell into a replacement book, for each spell level.
	LostBookHoursPerLevel = 1
	LostBookGoldPerLevel  = 10
)

// highestSlotLevel is the highest spell slot level a full caster of level has.
func highestSlotLevel(level int) int {
	highest := 0
	for i, n := range FullCasterSlots(level) {
		if n > 0 {
			highest = i + 1
		}
	}
	return highest
}

// CopyFoundSpellCost is the time and gold to copy a found spell of spellLevel.
func CopyFoundSpellCost(spellLevel int) (hours, gold int) {
	return spellLevel * FoundHoursPerLevel, spellLevel * FoundGoldPerLevel
}

// CopyFoundSpell copies a found Wizard spell, such as one on a spell scroll,
// into the own book. It must be a level 1 or higher spell of the Wizard list,
// of a level the Wizard can prepare, that the book does not hold. The offered
// hours and gold must cover 2 hours and 50 GP per spell level. The scroll is
// the caller's item and is not touched here. After it, the spell is prepared
// like any other book spell.
func CopyFoundSpell(b *Build, level int, spell string, hours, gold int) (*SpellCopy, error) {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return nil, err
	}
	entry, ok := WizardListSpell(spell)
	switch {
	case !ok || entry.Level < 1:
		return nil, fmt.Errorf("only a level 1 or higher Wizard spell can be copied into the book")
	case entry.Level > highestSlotLevel(level):
		return nil, fmt.Errorf("a level %d Wizard cannot prepare a level %d spell", level, entry.Level)
	case slices.Contains(s.Book, spell):
		return nil, fmt.Errorf("%s is already in the book", entry.Name)
	}
	needHours, needGold := CopyFoundSpellCost(entry.Level)
	if hours < needHours || gold < needGold {
		return nil, fmt.Errorf("copying a found level %d spell takes %d hours and %d GP", entry.Level, needHours, needGold)
	}
	s.Book = append(slices.Clone(s.Book), spell)
	return &SpellCopy{Spell: spell, Hours: needHours, Gold: needGold, SourceIDs: []string{wizardSpellcastingSource}}, nil
}

// LostBook is the public account of replacing a lost spellbook.
type LostBook struct {
	// Spells are the spells the new book holds.
	Spells []string `json:"spells"`
	Hours  int      `json:"hours"`
	Gold   int      `json:"gold"`
	// SourceIDs name the rule applied.
	SourceIDs []string `json:"source_ids"`
}

// alwaysPrepared lists the spells the Wizard has prepared at all times: the
// prepared list, then Signature and Mastery spells, which stay outside it.
func (s *WizardSpellbook) alwaysPrepared() []string {
	return slices.Concat(s.Prepared, s.Signature, s.Mastery)
}

// ReplaceLostBook reconstructs a lost spellbook from the spells the Wizard has
// prepared, with the always prepared Signature and Mastery spells, at 1 hour
// and 10 GP per spell level each. Every other spell the old book held is gone
// until the Wizard finds it again. The offered hours and gold must cover the
// price. The cantrips, prepared list and Savant record stay.
func ReplaceLostBook(b *Build, level int, hours, gold int) (*LostBook, error) {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return nil, err
	}
	keep := s.alwaysPrepared()
	if len(keep) == 0 {
		return nil, fmt.Errorf("a lost book can only be rebuilt from prepared spells, and none are prepared")
	}
	needHours, needGold := 0, 0
	for _, id := range keep {
		spell, _ := WizardListSpell(id)
		needHours += spell.Level * LostBookHoursPerLevel
		needGold += spell.Level * LostBookGoldPerLevel
	}
	if hours < needHours || gold < needGold {
		return nil, fmt.Errorf("rebuilding the book takes %d hours and %d GP", needHours, needGold)
	}
	// Keep the old order for the spells that remain.
	var next []string
	for _, id := range s.Book {
		if slices.Contains(keep, id) {
			next = append(next, id)
		}
	}
	s.Book = next
	return &LostBook{Spells: slices.Clone(next), Hours: needHours, Gold: needGold, SourceIDs: []string{wizardSpellcastingSource}}, nil
}

// ChooseSpellMastery records the level 18 Wizard's Spell Mastery: one level 1
// and one level 2 spell of its own book, each with an Action casting time.
// They are always prepared and never count against the prepared list, so a
// spell in the prepared list is refused. It can be done once.
func ChooseSpellMastery(b *Build, level int, levelOne, levelTwo string) error {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return err
	}
	if len(s.Mastery) != 0 || level < MasteryLevelMin {
		return fmt.Errorf("choose Spell Mastery once, from Wizard level %d", MasteryLevelMin)
	}
	next := s.clone()
	next.Mastery = []string{levelOne, levelTwo}
	if err := validateWizardSpellbook(level, b.Features.Subclass, next); err != nil {
		return err
	}
	s.Mastery = next.Mastery
	return nil
}

// ReplaceSpellMastery is the level 18 Wizard's Long Rest study (SRD 5.2.1 PDF
// p. 79; adapted, see Attribution): when it finishes a Long Rest it may
// replace one of its Spell Mastery spells with a different spell of its own
// book of the same level and an Action casting time. Only one is replaced per
// rest, so the caller makes this choice once; a level 2 spell can't replace
// the level 1 one, and the new spell can't be in the prepared list.
func ReplaceSpellMastery(b *Build, level int, drop, add string) error {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return err
	}
	i := slices.Index(s.Mastery, drop)
	if level < MasteryLevelMin || len(s.Mastery) != 2 || i < 0 || add == drop {
		return fmt.Errorf("replace one of your Spell Mastery spells with a different book spell of its level")
	}
	next := s.clone()
	next.Mastery[i] = add
	if err := validateWizardSpellbook(level, b.Features.Subclass, next); err != nil {
		return err
	}
	s.Mastery = next.Mastery
	return nil
}

// ReplaceCantrip swaps one known cantrip for another Wizard cantrip it does
// not know. It is a Long Rest choice, made once by the caller per rest.
func ReplaceCantrip(b *Build, level int, drop, add string) error {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return err
	}
	next := s.clone()
	i := slices.Index(next.Cantrips, drop)
	if i < 0 || slices.Contains(next.Cantrips, add) {
		return fmt.Errorf("replace a known cantrip with a Wizard cantrip you do not know")
	}
	next.Cantrips[i] = add
	if err := validateWizardSpellbook(level, b.Features.Subclass, next); err != nil {
		return err
	}
	s.Cantrips = next.Cantrips
	return nil
}

// Long Rest choices a Wizard makes as the rest finishes (#1774, #1766, #1786).
// A Long Rest entry is the usual entry, then optionally "+prepare=a,b,c" (the
// new prepared list), "+cantrip=old>new" (one cantrip replaced) and
// "+mastery=old>new" (one Spell Mastery spell replaced), in that order. A
// Druid may then add "+form=old>new" (one known Wild Shape form replaced) and
// a Circle of the Land Druid "+land=<land>" (the current land).
const (
	longRestPrepare = "+prepare="
	longRestCantrip = "+cantrip="
	longRestMastery = "+mastery="
	longRestForm    = "+form="
	longRestLand    = "+land="
)

// LongRestChoices are the Wizard's and the Druid's choices in a Long Rest
// entry.
type LongRestChoices struct {
	// Prepare is the new prepared list, when the Wizard changes it.
	Prepare []string
	// Drop and Add replace one cantrip, when set.
	Drop, Add string
	// MasteryDrop and MasteryAdd replace one Spell Mastery spell, when set.
	MasteryDrop, MasteryAdd string
	// FormDrop and FormAdd replace one known Wild Shape form, when set, and
	// Land is the Circle of the Land Druid's chosen land.
	FormDrop, FormAdd string
	Land              string
}

// None reports an entry with no choice.
func (c LongRestChoices) None() bool { return !c.wizard() && !c.druid() }

func (c LongRestChoices) wizard() bool {
	return len(c.Prepare) > 0 || c.Drop != "" || c.MasteryDrop != ""
}

func (c LongRestChoices) druid() bool { return c.FormDrop != "" || c.Land != "" }

// LongRestEntry writes the one canonical spelling of a Long Rest entry with
// the Wizard's choices.
func LongRestEntry(base string, c LongRestChoices) string {
	if len(c.Prepare) > 0 {
		base += longRestPrepare + strings.Join(c.Prepare, ",")
	}
	if c.Drop != "" {
		base += longRestCantrip + c.Drop + ">" + c.Add
	}
	if c.MasteryDrop != "" {
		base += longRestMastery + c.MasteryDrop + ">" + c.MasteryAdd
	}
	if c.FormDrop != "" {
		base += longRestForm + c.FormDrop + ">" + c.FormAdd
	}
	if c.Land != "" {
		base += longRestLand + c.Land
	}
	return base
}

// ParseLongRestChoices splits a Long Rest entry into its rest part and the
// Wizard's choices. Only the canonical spelling is read, and only a rest that
// finishes carries choices.
func ParseLongRestChoices(entry string) (base string, c LongRestChoices, ok bool) {
	base, rest, found := strings.Cut(entry, "+")
	if found {
		rest = "+" + rest
	}
	if _, stopped, valid := ParseLongRestEntry(base); !valid || (found && stopped > 0) {
		return "", c, false
	}
	if before, after, ok := strings.Cut(rest, longRestLand); ok {
		if c.Land = after; c.Land == "" {
			return "", LongRestChoices{}, false
		}
		rest = before
	}
	if before, after, ok := strings.Cut(rest, longRestForm); ok {
		c.FormDrop, c.FormAdd, ok = strings.Cut(after, ">")
		if !ok || c.FormDrop == "" || c.FormAdd == "" {
			return "", LongRestChoices{}, false
		}
		rest = before
	}
	if before, after, ok := strings.Cut(rest, longRestMastery); ok {
		c.MasteryDrop, c.MasteryAdd, ok = strings.Cut(after, ">")
		if !ok || c.MasteryDrop == "" || c.MasteryAdd == "" {
			return "", LongRestChoices{}, false
		}
		rest = before
	}
	if cantrip, after, ok := strings.Cut(rest, longRestCantrip); ok {
		c.Drop, c.Add, ok = strings.Cut(after, ">")
		if !ok || c.Drop == "" || c.Add == "" {
			return "", LongRestChoices{}, false
		}
		rest = cantrip
	}
	if list, ok := strings.CutPrefix(rest, longRestPrepare); ok {
		if c.Prepare = strings.Split(list, ","); slices.Contains(c.Prepare, "") {
			return "", LongRestChoices{}, false
		}
	} else if rest != "" {
		return "", LongRestChoices{}, false
	}
	misspelled := func(id string) bool { return id != "" && !spellIDPattern.MatchString(id) }
	if entry != LongRestEntry(base, c) || slices.ContainsFunc(c.Prepare, misspelled) || misspelled(c.Drop) || misspelled(c.Add) || misspelled(c.MasteryDrop) || misspelled(c.MasteryAdd) || misspelled(c.FormDrop) || misspelled(c.FormAdd) || misspelled(c.Land) {
		return "", LongRestChoices{}, false
	}
	return base, c, true
}

// spellIDPattern is the spelling of a spell ID in a Long Rest entry.
var spellIDPattern = regexp.MustCompile(`^[a-z0-9-]+$`)

// applyLongRestChoices changes the Wizard's prepared list and cantrips as a
// Long Rest finishes. A refused choice changes nothing.
func applyLongRestChoices(b *Build, level int, c LongRestChoices) error {
	if c.None() {
		return nil
	}
	if c.druid() {
		if b == nil || b.Features == nil {
			return fmt.Errorf("only a Druid replaces a Wild Shape form or chooses a land on a Long Rest")
		}
		// A refused choice changes nothing: the Druid's ledger is restored.
		saved := b.Features.clone()
		if err := applyDruidLongRestChoices(b, level, c); err != nil {
			*b.Features = saved
			return err
		}
	}
	if !c.wizard() {
		return nil
	}
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return fmt.Errorf("only a Wizard changes its spells on a Long Rest")
	}
	saved := s.clone()
	if len(c.Prepare) > 0 {
		if err := PrepareSpells(b, level, c.Prepare); err != nil {
			return err
		}
	}
	if c.Drop != "" {
		if err := ReplaceCantrip(b, level, c.Drop, c.Add); err != nil {
			*s = *saved
			return err
		}
	}
	if c.MasteryDrop != "" {
		if err := ReplaceSpellMastery(b, level, c.MasteryDrop, c.MasteryAdd); err != nil {
			*s = *saved
			return err
		}
	}
	return nil
}

// LongRestChoiceReason names why the Wizard's choices in a Long Rest entry
// would be refused, or "". It changes nothing.
func LongRestChoiceReason(b *Build, sheet *CharacterSheet, entry string) string {
	_, c, ok := ParseLongRestChoices(entry)
	if !ok {
		return "Choose an uninterrupted or resumed Long Rest, then the spells to prepare, a cantrip, a Wild Shape form to replace or a land."
	}
	if c.None() {
		return ""
	}
	if b == nil || b.Features == nil || sheet == nil || (c.wizard() && b.Features.Spellbook == nil) {
		return "Only a Wizard changes its spells on a Long Rest."
	}
	probe := *b
	features := b.Features.clone()
	probe.Features = &features
	if err := applyLongRestChoices(&probe, hitDiceLevel(sheet), c); err != nil {
		return err.Error()
	}
	return ""
}

func hitDiceLevel(sheet *CharacterSheet) int {
	_, level := hitDiceResource(sheet)
	return level
}

// Memorize Spell (#1783, PDF p. 79). A Wizard of level 5 or more who finishes
// a Short Rest may study the book and replace one level 1 or higher spell it
// has prepared with another level 1 or higher spell of the book. The Short
// Rest entry carries the swap as "+memorize=old>new" after the usual entry;
// no such part means no study and nothing changes.
const shortRestMemorize = "+memorize="

// MemorizeSwap is the one swap a Short Rest entry names.
type MemorizeSwap struct{ Old, New string }

// ShortRestMemorizeEntry writes the one canonical spelling of a Short Rest
// entry with a Memorize Spell swap.
func ShortRestMemorizeEntry(base string, m MemorizeSwap) string {
	if m == (MemorizeSwap{}) {
		return base
	}
	return base + shortRestMemorize + m.Old + ">" + m.New
}

// ParseShortRestMemorize splits a Short Rest entry into its Hit Dice and
// Restoration part and the swap. Only the canonical spelling is read, and
// exactly one swap: a list of swaps or an empty side is refused.
func ParseShortRestMemorize(entry string) (base string, m MemorizeSwap, ok bool) {
	base, swap, found := strings.Cut(entry, shortRestMemorize)
	if found {
		var cut bool
		if m.Old, m.New, cut = strings.Cut(swap, ">"); !cut || !spellIDPattern.MatchString(m.Old) || !spellIDPattern.MatchString(m.New) {
			return "", MemorizeSwap{}, false
		}
	}
	if _, _, valid := ParseShortRestEntry(base); !valid || entry != ShortRestMemorizeEntry(base, m) {
		return "", MemorizeSwap{}, false
	}
	return base, m, true
}

// MemorizeSpell replaces one prepared spell with another spell of the own
// book, in place. It needs Wizard level 5. The old spell must be in the
// prepared list: a cantrip, a spell that is not prepared and an always
// prepared Signature or Mastery spell are refused. The new one must be a
// different level 1 or higher spell the book holds, not already prepared or
// always prepared, of a level the slots reach. A refused swap changes nothing.
func MemorizeSpell(b *Build, level int, old, replacement string) error {
	s, err := wizardSpellbook(b, level)
	if err != nil {
		return err
	}
	if level < MemorizeLevelMin {
		return fmt.Errorf("Memorize Spell needs Wizard level %d", MemorizeLevelMin)
	}
	switch i := slices.Index(s.Prepared, old); {
	case slices.Contains(s.Signature, old) || slices.Contains(s.Mastery, old):
		return fmt.Errorf("%s is always prepared and cannot be replaced", old)
	case slices.Contains(s.Cantrips, old):
		return fmt.Errorf("%s is a cantrip; Memorize Spell replaces a level 1 or higher spell", old)
	case i < 0:
		return fmt.Errorf("%s is not one of your prepared spells", old)
	case old == replacement:
		return fmt.Errorf("choose a different spell to memorize")
	case !slices.Contains(s.Book, replacement):
		return fmt.Errorf("%s is not a level 1 or higher spell of your spellbook", replacement)
	case slices.Contains(s.Prepared, replacement) || slices.Contains(s.Signature, replacement) || slices.Contains(s.Mastery, replacement):
		return fmt.Errorf("%s is already prepared", replacement)
	default:
		next := slices.Clone(s.Prepared)
		next[i] = replacement
		return PrepareSpells(b, level, next)
	}
}

// MemorizeReason names why a Short Rest entry's swap would be refused, or "".
// It changes nothing.
func MemorizeReason(b *Build, sheet *CharacterSheet, entry string) string {
	_, m, ok := ParseShortRestMemorize(entry)
	if !ok {
		return "Choose how many Hit Dice to spend, then one prepared spell to replace and one spell of your book to memorize."
	}
	if m == (MemorizeSwap{}) {
		return ""
	}
	if b == nil || b.Features == nil || b.Features.Spellbook == nil || !HasFeature(sheet, FeatureMemorizeSpell) {
		return "Only a Wizard of level 5 or higher memorizes a spell."
	}
	probe := *b
	features := *b.Features
	features.Spellbook = b.Features.Spellbook.clone()
	probe.Features = &features
	if err := MemorizeSpell(&probe, hitDiceLevel(sheet), m.Old, m.New); err != nil {
		return err.Error()
	}
	return ""
}

// applyDruidLongRestChoices replaces one known Wild Shape form and sets the
// Circle of the Land Druid's land, in that order.
func applyDruidLongRestChoices(b *Build, level int, c LongRestChoices) error {
	if b == nil || b.Features == nil || b.Class != "druid" {
		return fmt.Errorf("only a Druid replaces a Wild Shape form or chooses a land on a Long Rest")
	}
	if c.FormDrop != "" {
		if err := ReplaceKnownForm(b, level, c.FormDrop, c.FormAdd); err != nil {
			return err
		}
	}
	if c.Land != "" {
		return SelectLand(b, level, c.Land)
	}
	return nil
}
