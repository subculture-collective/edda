package srd521

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// The isolated Wizard and Sorcerer class feature fixtures (SRD 5.2.1 PDF pp.
// 64-70 and 77-82; adapted, see Attribution). An entitled Wizard or Sorcerer of
// any level from 1 to 20 projects the spell slots, Sorcery Points and Innate
// Sorcery uses its class table gives. A Wizard also holds its saved cantrips,
// spellbook and prepared spells, checked against the printed Wizard list.
// Neither can cast: they grant no spell access, creation, advancement or
// production eligibility.
const (
	FeatureWizardSpellcasting   = "wizard-spellcasting"
	FeatureMemorizeSpell        = "memorize-spell"
	FeatureScholar              = "scholar"
	FeatureSorcererSpellcasting = "sorcerer-spellcasting"
	FeatureInnateSorcery        = "innate-sorcery"
	FeatureFontOfMagic          = "font-of-magic"
	// ResourceSorceryPoints is the Sorcery Point pool's resource ID.
	ResourceSorceryPoints = "sorcery-points"

	// Evoker is the Wizard subclass, DraconicSorcery the Sorcerer's.
	Evoker          = "evoker"
	DraconicSorcery = "draconic-sorcery"

	wizardSpellcastingSource   = prefix + "wizard/spellcasting"
	scholarSource              = prefix + "wizard/scholar"
	memorizeSpellSource        = prefix + "wizard/memorize-spell"
	sorcererSpellcastingSource = prefix + "sorcerer/spellcasting"
	innateSorcerySource        = prefix + "sorcerer/innate-sorcery"
	fontOfMagicSource          = prefix + "sorcerer/font-of-magic"

	// InnateSorceryUses is the class table's Innate Sorcery column.
	InnateSorceryUses = 2
	// InnateSorcerySeconds is the one minute the feature lasts.
	InnateSorcerySeconds = 60
	// SorceryPointsLevelMin is the Sorcerer level that gives the pool.
	SorceryPointsLevelMin = 2

	spellbookPounds   = 3
	spellbookPages    = 100
	spellbookSize     = "Tiny"
	spellbookTextMax  = 60
	scholarLevelMin   = 2
	wizardPreparedMax = 25
)

// ScholarSkills are the skills Scholar can give Expertise in.
var ScholarSkills = []string{"arcana", "history", "investigation", "medicine", "nature", "religion"}

// wizardCantrips is the Wizard table's Cantrips column; wizardPrepared its
// Prepared Spells column.
func wizardCantrips(level int) int {
	switch {
	case level >= 10:
		return 5
	case level >= 4:
		return 4
	}
	return 3
}

var wizardPrepared = [20]int{4, 5, 6, 7, 9, 10, 11, 12, 14, 15, 16, 16, 17, 18, 19, 21, 22, 23, 24, 25}

// WizardCantripCount is the number of Wizard cantrips known at a Wizard level.
func WizardCantripCount(level int) int {
	if level < 1 || level > 20 {
		return 0
	}
	return wizardCantrips(level)
}

// WizardPreparedCount is the Wizard's Prepared Spells column at a Wizard level.
func WizardPreparedCount(level int) int {
	if level < 1 || level > 20 {
		return 0
	}
	return wizardPrepared[level-1]
}

// SorceryPoints is the Sorcery Point pool at a Sorcerer level: none at level 1,
// then the Sorcerer level.
func SorceryPoints(level int) int {
	if level < SorceryPointsLevelMin || level > 20 {
		return 0
	}
	return level
}

// WizardSpellbook is a Wizard's saved spell state. Spells are
// printed Wizard list IDs. Cantrips are the known cantrips, Book the level 1 or
// higher spells the book holds and Prepared the spells prepared from it.
type WizardSpellbook struct {
	Cantrips []string `json:"cantrips"`
	Book     []string `json:"book"`
	Prepared []string `json:"prepared,omitempty"`
	// Signature is the level 20 Wizard's two always prepared level 3 spells
	// (#1787); Savant is the Evoker's two free Evocation spells, already in the
	// Book (#1791). Neither counts against Prepared.
	Signature []string `json:"signature,omitempty"`
	Savant    []string `json:"savant,omitempty"`
	// Mastery is the level 18 Wizard's Spell Mastery pair: a level 1 and a
	// level 2 book spell with an Action casting time, always prepared and
	// outside the Prepared count (#1784).
	Mastery []string `json:"mastery,omitempty"`
	// Appearance and Material are the owner's choices for how the book looks
	// and what it is made of.
	Appearance string `json:"appearance,omitempty"`
	Material   string `json:"material,omitempty"`
	// Item is the item the spellbook is. Without one the book was never an item
	// of its own and is always at hand. Away reports that the item isn't with
	// the Wizard; the game sets it each time it reads the character.
	Item string `json:"item,omitempty"`
	Away bool   `json:"away,omitempty"`
	// Unwritten are spells of Wizard levels gained while the book was away:
	// they join the book once one is at hand. Remembered are spells that the
	// Wizard has prepared and the current book lacks, until it writes them or
	// stops preparing them (spell_books.go).
	Unwritten  []string `json:"unwritten,omitempty"`
	Remembered []string `json:"remembered,omitempty"`
}

func (s *WizardSpellbook) clone() *WizardSpellbook {
	if s == nil {
		return nil
	}
	c := *s
	c.Cantrips, c.Book, c.Prepared = slices.Clone(s.Cantrips), slices.Clone(s.Book), slices.Clone(s.Prepared)
	c.Signature, c.Savant, c.Mastery = slices.Clone(s.Signature), slices.Clone(s.Savant), slices.Clone(s.Mastery)
	c.Unwritten, c.Remembered = slices.Clone(s.Unwritten), slices.Clone(s.Remembered)
	return &c
}

func validSpellbookText(text string) bool {
	return len([]rune(text)) <= spellbookTextMax && !strings.ContainsFunc(text, func(r rune) bool { return unicode.IsControl(r) }) && text == strings.TrimSpace(text)
}

// validateWizardSpellbook rejects a spellbook the Wizard of that level cannot
// have: the wrong cantrip count, a spell the printed list lacks, a cantrip in
// the book, a prepared spell outside the book, above the table's count or
// above the highest spell slot level.
func validateWizardSpellbook(level int, subclass string, s *WizardSpellbook) error {
	invalid := func(format string, args ...any) error {
		return fmt.Errorf("invalid Wizard spellbook: "+format, args...)
	}
	if s == nil {
		return invalid("a Wizard needs its saved spellbook")
	}
	if len(s.Cantrips) != WizardCantripCount(level) {
		return invalid("a level %d Wizard knows %d cantrips", level, WizardCantripCount(level))
	}
	seen := map[string]bool{}
	for _, id := range s.Cantrips {
		if spell, ok := WizardListSpell(id); !ok || spell.Level != 0 || seen[id] {
			return invalid("cantrip %q is not a distinct Wizard cantrip", id)
		}
		seen[id] = true
	}
	if len(s.Book) == 0 {
		return invalid("the book holds no level 1 or higher spell")
	}
	inBook := map[string]bool{}
	for _, id := range s.Book {
		if spell, ok := WizardListSpell(id); !ok || spell.Level < 1 || inBook[id] {
			return invalid("book spell %q is not a distinct Wizard spell of level 1 or higher", id)
		}
		inBook[id] = true
	}
	// The Wizard also knows what it will write and what it only has prepared.
	known := maps.Clone(inBook)
	for _, id := range slices.Concat(s.Unwritten, s.Remembered) {
		if spell, ok := WizardListSpell(id); !ok || spell.Level < 1 || known[id] {
			return invalid("%q is not a distinct Wizard spell outside the book", id)
		}
		known[id] = true
	}
	if len(s.Prepared) > WizardPreparedCount(level) {
		return invalid("a level %d Wizard prepares at most %d spells", level, WizardPreparedCount(level))
	}
	highest := highestSlotLevel(level)
	prepared := map[string]bool{}
	for _, id := range s.Prepared {
		spell, _ := WizardListSpell(id)
		if !known[id] || prepared[id] || spell.Level > highest {
			return invalid("prepared spell %q is not a distinct book spell of a slot level the Wizard has", id)
		}
		prepared[id] = true
	}
	if err := validateSignatureAndSavant(level, subclass, s, known, prepared); err != nil {
		return err
	}
	if !validSpellbookText(s.Appearance) || !validSpellbookText(s.Material) {
		return invalid("appearance and material are short plain text")
	}
	return nil
}

// SheetSpellbook is the owner's view of the Wizard's spellbook.
type SheetSpellbook struct {
	Size        string   `json:"size"`
	WeightLb    int      `json:"weight_lb"`
	Pages       int      `json:"pages"`
	Appearance  string   `json:"appearance,omitempty"`
	Material    string   `json:"material,omitempty"`
	Cantrips    []string `json:"cantrips"`
	Book        []string `json:"book"`
	Prepared    []string `json:"prepared"`
	PreparedMax int      `json:"prepared_max"`
	Signature   []string `json:"signature,omitempty"`
	Savant      []string `json:"savant,omitempty"`
	Mastery     []string `json:"mastery,omitempty"`
	// Away reports a spellbook that isn't with the Wizard. Unwritten and
	// Remembered are the spells it doesn't hold (WizardSpellbook).
	Away       bool     `json:"away,omitempty"`
	Unwritten  []string `json:"unwritten,omitempty"`
	Remembered []string `json:"remembered,omitempty"`
	SourceIDs  []string `json:"source_ids"`
}

func newSheetSpellbook(level int, s *WizardSpellbook) *SheetSpellbook {
	return &SheetSpellbook{Size: spellbookSize, WeightLb: spellbookPounds, Pages: spellbookPages, Appearance: s.Appearance, Material: s.Material,
		Cantrips: slices.Clone(s.Cantrips), Book: slices.Clone(s.Book), Prepared: append([]string{}, s.Prepared...), PreparedMax: WizardPreparedCount(level), Signature: slices.Clone(s.Signature), Savant: slices.Clone(s.Savant), Mastery: slices.Clone(s.Mastery),
		Away: s.Away, Unwritten: slices.Clone(s.Unwritten), Remembered: slices.Clone(s.Remembered),
		SourceIDs: []string{wizardSpellcastingSource}}
}

// Spellbook readers: the owner, or a creature that has Identify cast on it.
const (
	SpellbookOwner    = "owner"
	SpellbookIdentify = "identify"
)

// ReadSpellbook returns the level 1 or higher spells a reader can see in the
// sheet's spellbook. Only its owner and an Identify reader can read it; nobody
// else sees even that it holds spells. The pages give the book no spell
// capacity.
func ReadSpellbook(sheet *CharacterSheet, reader string) ([]string, error) {
	if sheet == nil || sheet.Spellbook == nil || !IsClassFeatureFixture(sheet) {
		return nil, fmt.Errorf("this character has no spellbook")
	}
	if reader != SpellbookOwner && reader != SpellbookIdentify {
		return nil, fmt.Errorf("only the owner or an Identify reader can read this spellbook")
	}
	return slices.Clone(sheet.Spellbook.Book), nil
}

// validateScholar rejects an Expertise a Wizard cannot have: Scholar gives one
// already proficient skill from its list, from Wizard level 2.
func validateScholar(level int, b *Build) error {
	if len(b.Expertise) == 0 {
		return nil
	}
	if b.Class != "wizard" || level < scholarLevelMin || len(b.Expertise) != 1 || !slices.Contains(ScholarSkills, b.Expertise[0]) || !slices.Contains(b.Skills, b.Expertise[0]) {
		return fmt.Errorf("invalid Scholar expertise")
	}
	return nil
}

// InnateSorceryReceipt is the public account of activating Innate Sorcery.
type InnateSorceryReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	UsesBefore   int    `json:"uses_before"`
	UsesAfter    int    `json:"uses_after"`
	// PointsSpent is the 2 Sorcery Points Sorcery Incarnate took in place of a
	// use, or 0.
	PointsSpent int `json:"points_spent,omitempty"`
	// StartedAt and EndsAt are campaign seconds.
	StartedAt int `json:"started_at"`
	EndsAt    int `json:"ends_at"`
	// Concentration is always false: Innate Sorcery needs none.
	Concentration bool     `json:"concentration"`
	SourceIDs     []string `json:"source_ids"`
}

// InnateSorceryActiveUntil returns the campaign second the saved Innate Sorcery
// ends, when it is still active at now.
func InnateSorceryActiveUntil(b *Build, now int) (int, bool) {
	if b == nil || b.Features == nil || b.Features.InnateSorceryUntil == nil || *b.Features.InnateSorceryUntil <= now {
		return 0, false
	}
	return *b.Features.InnateSorceryUntil, true
}

// InnateSorceryReason names why the Sorcerer cannot activate Innate Sorcery at
// campaign second now, or "". The caller checks the Bonus Action and turn.
func InnateSorceryReason(b *Build, sheet *CharacterSheet, now int) string {
	current, _ := resourceUses(sheet, FeatureInnateSorcery)
	switch {
	case !HasFeature(sheet, FeatureInnateSorcery) || b == nil || b.Features == nil || b.Class != "sorcerer":
		return "Innate Sorcery requires a Sorcerer."
	case current < 1 && !canPayIncarnate(b, sheet):
		if HasFeature(sheet, FeatureSorceryIncarnate) {
			return fmt.Sprintf("No Innate Sorcery use remains and fewer than %d Sorcery Points are left.", IncarnateCost)
		}
		return "No Innate Sorcery use remains."
	}
	if _, active := InnateSorceryActiveUntil(b, now); active {
		return "Innate Sorcery is already active."
	}
	return ""
}

// ActivateInnateSorcery spends one use and starts one minute of Innate Sorcery
// at campaign second now. It changes only b; the caller saves the spent count
// and end second.
func ActivateInnateSorcery(b *Build, sheet *CharacterSheet, now int) (*InnateSorceryReceipt, error) {
	if reason := InnateSorceryReason(b, sheet, now); reason != "" {
		return nil, fmt.Errorf("Innate Sorcery unavailable: %s", reason)
	}
	current, _ := resourceUses(sheet, FeatureInnateSorcery)
	end := now + InnateSorcerySeconds
	r := &InnateSorceryReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureInnateSorcery, UsesBefore: current, UsesAfter: current - 1, StartedAt: now, EndsAt: end, SourceIDs: []string{innateSorcerySource}}
	if current < 1 {
		// Sorcery Incarnate: with no use left, two points pay for it.
		b.Features.SorceryPointsSpent += IncarnateCost
		r.UsesAfter, r.PointsSpent = 0, IncarnateCost
		r.SourceIDs = append(r.SourceIDs, sorceryIncarnateSource)
	} else {
		b.Features.InnateSorcerySpent++
	}
	b.Features.InnateSorceryUntil = &end
	return r, nil
}

// ApplyInnateSorcery lists an active Innate Sorcery on the sheet. The
// spell save DC and attack Advantage it gives belong to the casting that
// triggers them; nothing here applies them.
func ApplyInnateSorcery(b *Build, sheet *CharacterSheet, now int) {
	if end, active := InnateSorceryActiveUntil(b, now); active && HasFeature(sheet, FeatureInnateSorcery) {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"innate-sorcery-active", fmt.Sprintf("Innate Sorcery active until campaign second %d (%d seconds left)", end, end-now), innateSorcerySource, false})
	}
}
