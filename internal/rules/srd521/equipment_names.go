package srd521

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// Names of listed Equipment as people write them. The catalogue sorts some
// nouns first ("Lantern, Hooded") and names a focus or symbol by its form alone
// ("Crystal"), so names are compared by their words, in any order.

// EquipmentNameKey is what two spellings of one Equipment name share: the same
// words in any order, whatever the case, apostrophes, articles or plural.
func EquipmentNameKey(name string) string {
	name = strings.NewReplacer("’", "", "'", "").Replace(strings.ToLower(name))
	words := strings.FieldsFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	words = slices.DeleteFunc(words, func(word string) bool {
		return slices.Contains([]string{"a", "an", "the", "of", "and", "or", "some"}, word)
	})
	for i, word := range words {
		words[i] = singular(word)
	}
	slices.Sort(words)
	return strings.Join(words, " ")
}

func singular(word string) string {
	for _, ending := range []string{"ches", "shes", "xes"} {
		if strings.HasSuffix(word, ending) {
			return strings.TrimSuffix(word, "es")
		}
	}
	if len(word) > 3 && strings.HasSuffix(word, "s") && !strings.HasSuffix(word, "ss") {
		return strings.TrimSuffix(word, "s")
	}
	return word
}

// equipmentFamilies names the families whose catalogue variants are known by
// their form alone.
var equipmentFamilies = map[string]string{
	"arcane-focus": "Arcane Focus", "druidic-focus": "Druidic Focus", "holy-symbol": "Holy Symbol",
	"musical-instrument": "Musical Instrument", "gaming-set": "Gaming Set",
}

// equipmentAliases are other common names, by the name of the listing.
var equipmentAliases = map[string][]string{
	"Amulet": {"Holy Symbol"}, "Bolts": {"Crossbow Bolts"}, "Dice": {"Dice Set"}, "Staff": {"Arcane Focus (Quarterstaff)"},
	"Wooden staff": {"Druidic Focus (Quarterstaff)"}, "Leather Armor": {"Leather"}, "Plate Armor": {"Plate"}, "Splint Armor": {"Splint"},
	"Half Plate Armor": {"Half Plate"}, "Padded Armor": {"Padded"}, "Studded Leather Armor": {"Studded Leather"}, "Ink Pen": {"Quill"},
	"Chain Mail": {"Chain Mail Armor"}, "Playing cards": {"Deck of Cards", "Card Deck"},
}

var equipmentNames = sync.OnceValues(func() (map[string]EquipmentListing, error) {
	listings, err := equipmentListings()
	if err != nil {
		return nil, err
	}
	names := map[string]EquipmentListing{}
	for _, listing := range listings {
		spellings := append([]string{listing.Name}, equipmentAliases[listing.Name]...)
		family, _, _ := strings.Cut(strings.TrimPrefix(listing.Identity, itemIdentityPrefix), "/")
		if title := equipmentFamilies[family]; title != "" {
			spellings = append(spellings, title+" "+listing.Name)
		}
		for _, spelling := range spellings {
			key := EquipmentNameKey(spelling)
			if other, taken := names[key]; taken && other.Identity != listing.Identity {
				return nil, fmt.Errorf("%s and %s share the name %q", other.Identity, listing.Identity, key)
			}
			names[key] = listing
		}
	}
	return names, nil
})

// EquipmentNamed finds the listed Equipment or priced spell component that name
// means. When there is none, its error names the closest listed Equipment.
func EquipmentNamed(name string) (EquipmentListing, error) {
	names, err := equipmentNames()
	if err != nil {
		return EquipmentListing{}, err
	}
	key := EquipmentNameKey(name)
	if listing, ok := names[key]; ok {
		return listing, nil
	}
	if component, found, err := componentNamed(name); found {
		return component, err
	}
	words := strings.Fields(key)
	shared := map[string]int{}
	for other, listing := range names {
		n := 0
		for _, word := range strings.Fields(other) {
			if slices.Contains(words, word) {
				n++
			}
		}
		if n > 0 {
			shared[listing.Name] = max(shared[listing.Name], n)
		}
	}
	close := make([]string, 0, len(shared))
	for listed := range shared {
		close = append(close, listed)
	}
	slices.SortFunc(close, func(a, b string) int {
		if shared[a] != shared[b] {
			return shared[b] - shared[a]
		}
		return strings.Compare(a, b)
	})
	hint := ""
	if len(close) > 0 {
		hint = "; the list has " + strings.Join(close[:min(len(close), 5)], ", ")
	}
	return EquipmentListing{}, fmt.Errorf("%w: %q is not on the equipment list%s", ErrNoEquipmentListing, name, hint)
}

// CreationID is the short ID a character's starting equipment is saved under,
// which every action on an item reads.
func (l EquipmentListing) CreationID() string {
	if c, _, ok := l.Component(); ok {
		return c.ID
	}
	family, variant, _ := strings.Cut(strings.TrimPrefix(l.Identity, itemIdentityPrefix), "/variant/")
	switch family {
	case "ammunition", "musical-instrument":
		return variant
	case "holy-symbol":
		return HolySymbolID
	case "gaming-set":
		return family + "/variant/" + variant
	case "arcane-focus":
		if variant == "staff" {
			variant = focusStaff
		}
		return arcaneFocusPrefix + variant
	case "druidic-focus":
		if variant == "wooden-staff" {
			variant = focusStaff
		}
		return druidicFocusPrefix + variant
	}
	return family
}

// HealingPotionPriceCP is the Potion of Healing's price in the equipment list.
const HealingPotionPriceCP = 5000

// StoryGift is one kind of item the storyteller can hand a character.
type StoryGift struct {
	ID       string
	Name     string
	ItemType string
	// PriceCP is the listed price of Pieces of it.
	PriceCP int64
	Pieces  int
	// Single is set for an item whose record can't stand for several.
	Single bool
	// ComponentGP is what a priced spell component is worth, or 0.
	ComponentGP int
}

// StoryGiftNamed finds the listed Equipment, priced spell component or Potion of
// Healing that name means.
func StoryGiftNamed(name string) (StoryGift, error) {
	if slices.Contains([]string{EquipmentNameKey("Potion of Healing"), EquipmentNameKey("Healing Potion")}, EquipmentNameKey(name)) {
		return StoryGift{ID: healingPotionSlug, Name: "Potion of Healing", ItemType: "consumable", PriceCP: HealingPotionPriceCP, Pieces: 1}, nil
	}
	listing, err := EquipmentNamed(name)
	if err != nil {
		return StoryGift{}, err
	}
	gift := StoryGift{ID: listing.CreationID(), Name: listing.Name, ItemType: listing.ItemType(), PriceCP: listing.PriceCP, Pieces: 1}
	switch family, _, _ := strings.Cut(strings.TrimPrefix(listing.Identity, itemIdentityPrefix), "/"); family {
	case "holy-symbol":
		gift.Name = equipmentFamilies[family]
	case "arcane-focus", "druidic-focus":
		gift.Name = equipmentFamilies[family] + " (" + listing.Name + ")"
	}
	component, gp, _ := listing.Component()
	gift.Single = gift.ItemType == "armor" || gift.ID == "waterskin" || component.Single
	gift.ComponentGP = gp
	if _, pieces := AmmunitionBundle(listing.Identity); pieces > 0 {
		gift.Pieces = pieces
	}
	return gift, nil
}
