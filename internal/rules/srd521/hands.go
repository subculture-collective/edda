package srd521

import (
	"encoding/json"
	"slices"
	"strings"
)

// The kinds of Spellcasting Focus a character holds in a hand. A Wizard can
// use its own spellbook as one.
const (
	FocusArcane  = "arcane"
	FocusDruidic = "druidic"
	FocusBook    = "spellbook"
	// FocusHat is a Hat of Many Spells, which serves the Wizard who is attuned to it.
	FocusHat = "hat"
)

// HandItem is what an item record is once it is in a hand: a weapon, a
// Spellcasting Focus or, for a staff, both. A magic wand is neither.
type HandItem struct {
	Slug string
	Name string
	// Weapon is the Weapons table row's id, or "". A focus staff is also a
	// Quarterstaff.
	Weapon string
	// Focus is the kind of Spellcasting Focus, or "".
	Focus    string
	SourceID string
	// Owner is the Wizard a spellbook belongs to.
	Owner string
}

const (
	wizardBookFocus      = "srd-5.2.1:character/feature/wizard/spellcasting"
	focusStaff           = "quarterstaff"
	arcaneFocusPrefix    = "arcane-focus-"
	druidicFocusPrefix   = "druidic-focus-"
	spellbookID          = "spellbook"
	arcaneFocusIdentity  = itemIdentityPrefix + "arcane-focus/variant/"
	druidicFocusIdentity = itemIdentityPrefix + "druidic-focus/variant/"
)

// focusNames are the hand-held foci of the Equipment tables, by the slug a
// creation build saves. Holy Symbols are not among them: one can be worn or
// borne on a Shield.
var focusNames = map[string]string{
	arcaneFocusPrefix + "crystal":             "Crystal",
	arcaneFocusPrefix + "orb":                 "Orb",
	arcaneFocusPrefix + "rod":                 "Rod",
	arcaneFocusPrefix + "wand":                "Wand",
	arcaneFocusPrefix + focusStaff:            "Staff",
	druidicFocusPrefix + "sprig-of-mistletoe": "Sprig of Mistletoe",
	druidicFocusPrefix + "yew-wand":           "Yew Wand",
	druidicFocusPrefix + focusStaff:           "Wooden Staff",
	spellbookID:                               "Spellbook",
}

// recordSlug is the id an item record is known by: srd521_id, or the same name
// read from the catalogue identity of a bought item. A record that names both
// is known by its srd521_id.
func recordSlug(properties []byte) (slug string, both bool) {
	var record struct {
		ID   string `json:"srd521_id"`
		Item string `json:"srd521_item"`
	}
	if json.Unmarshal(properties, &record) != nil {
		return "", false
	}
	if record.ID != "" {
		return record.ID, record.Item != ""
	}
	for family, slug := range map[string]string{arcaneFocusIdentity: arcaneFocusPrefix, druidicFocusIdentity: druidicFocusPrefix} {
		if variant, ok := strings.CutPrefix(record.Item, family); ok {
			if variant == "staff" || variant == "wooden-staff" {
				variant = focusStaff
			}
			return slug + variant, false
		}
	}
	slug, variant, _ := strings.Cut(strings.TrimPrefix(record.Item, itemIdentityPrefix), "/variant/")
	if variant != "standard" {
		return "", false
	}
	return slug, false
}

// ReadHandItem reads what a record is in the hand. It is false for a record
// that is neither a weapon, a hand-held focus nor a magic wand Edda plays.
func ReadHandItem(properties []byte) (HandItem, bool) {
	if magic, ok := ReadMagicItem(properties); ok {
		return magic.handItem()
	}
	slug, both := recordSlug(properties)
	if weapon, ok := LookupWeapon(slug); ok {
		return HandItem{Slug: slug, Name: weapon.Name, Weapon: weapon.ID, SourceID: weapon.SourceID}, true
	}
	name, ok := focusNames[slug]
	if !ok || both {
		return HandItem{}, false
	}
	item := HandItem{Slug: slug, Name: name}
	switch {
	case slug == spellbookID:
		item.Focus, item.SourceID, item.Owner = FocusBook, wizardBookFocus, bookOwner(properties)
	case strings.HasPrefix(slug, arcaneFocusPrefix):
		item.Focus, item.SourceID = FocusArcane, arcaneFocusIdentity+strings.TrimPrefix(slug, arcaneFocusPrefix)
	default:
		item.Focus, item.SourceID = FocusDruidic, druidicFocusIdentity+strings.TrimPrefix(slug, druidicFocusPrefix)
	}
	if strings.HasSuffix(slug, "-"+focusStaff) {
		item.Weapon = focusStaff
		item.SourceID = map[string]string{FocusArcane: arcaneFocusIdentity + "staff", FocusDruidic: druidicFocusIdentity + "wooden-staff"}[item.Focus]
	}
	return item, true
}

func bookOwner(properties []byte) string {
	var book struct {
		Owner string `json:"srd521_wizard_owner"`
	}
	_ = json.Unmarshal(properties, &book)
	return book.Owner
}

// HandWeapon is the Weapons table row of a weapon record, a focus staff's
// being the Quarterstaff's.
func HandWeapon(properties []byte) (Weapon, bool) {
	item, ok := ReadHandItem(properties)
	if !ok || item.Weapon == "" {
		return Weapon{}, false
	}
	return LookupWeapon(item.Weapon)
}

// ClassFoci are the hand-held Spellcasting Foci a class casts through. The
// Bard's instrument and the Cleric's and Paladin's Holy Symbol are not
// tracked in a hand.
func ClassFoci(class string) []string {
	switch class {
	case "druid", "ranger":
		return []string{FocusDruidic}
	case "sorcerer", "warlock":
		return []string{FocusArcane}
	case "wizard":
		return []string{FocusArcane, FocusBook, FocusHat}
	}
	return nil
}

const componentPouchIdentity = itemIdentityPrefix + "component-pouch/variant/standard"

// IsComponentPouch reports a Component Pouch, which holds every Material component that has no
// price (PDF p. 95).
func IsComponentPouch(identity string) bool { return identity == componentPouchIdentity }

// CarriedFocus reports a Spellcasting Focus that serves the class while it is only carried. A
// Druid, a Warlock and a Wizard have to hold theirs.
func CarriedFocus(class, identity string) bool {
	switch class {
	case "bard":
		slug := GearSlug(identity)
		return strings.HasPrefix(identity, itemIdentityPrefix+"musical-instrument/variant/") || slices.Contains(bardInstruments, slug)
	case "cleric", "paladin":
		return strings.HasPrefix(identity, HolySymbolForms) || GearSlug(identity) == HolySymbolID
	case "ranger":
		return strings.HasPrefix(identity, druidicFocusIdentity) || strings.HasPrefix(GearSlug(identity), druidicFocusPrefix)
	case "sorcerer":
		return strings.HasPrefix(identity, arcaneFocusIdentity) || strings.HasPrefix(GearSlug(identity), arcaneFocusPrefix)
	}
	return false
}

// CastsThrough reports that a held focus serves the class's spells.
func CastsThrough(class, focus string) bool { return slices.Contains(ClassFoci(class), focus) }

// EmblemOnShield reports a class whose Holy Symbol can be borne on its Shield,
// which then serves a spell's Material component without a free hand.
func EmblemOnShield(class string) bool { return class == "cleric" || class == "paladin" }

// FocusServes reports a spell the class's Spellcasting Focus serves: a class
// spell, which a subclass's always-prepared spells also are, but not one the
// character has only from Magic Initiate or its species.
func FocusServes(b *Build, spell string) bool {
	return focusListSpell(b.Class, spell) || !initiateHolds(b, 20, spell)
}

// SpeciesMaterial reports a spell the character's species gives. Its unpriced
// Material component counts as at hand without a held Spellcasting Focus, as
// every spell's does for a class that casts without one.
func SpeciesMaterial(b *Build, level int, spell string) bool {
	return b.Species != nil && slices.ContainsFunc(b.species().spells(max(level, 1)), func(s speciesSpell) bool { return s.id == spell })
}

func focusListSpell(class, spell string) bool {
	var listed bool
	switch class {
	case "bard":
		_, listed = BardListSpell(spell)
	case "cleric":
		_, listed = ClericListSpell(spell)
	case "druid":
		_, listed = DruidListSpell(spell)
	case "paladin":
		_, listed = PaladinListSpell(spell)
	case "ranger":
		_, listed = RangerListSpell(spell)
	case "sorcerer":
		_, listed = SorcererListSpell(spell)
	case "warlock":
		_, listed = WarlockListSpell(spell)
	case "wizard":
		_, listed = WizardListSpell(spell)
	}
	return listed
}
