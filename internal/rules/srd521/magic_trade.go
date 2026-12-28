package srd521

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Magic Item Values by Rarity (SRD 5.2.1 pp. 205-206). A magic item changes
// hands only at a price the GM sets, under a campaign policy the GM turns on.
// The rarity value is a guide for the GM: nothing applies it as a price, and a
// sold magic item never fetches an automatic half.

// MagicValueSourceID cites the rarity values.
const MagicValueSourceID = "srd-5.2.1:content/magic-items/magic-item-values-by-rarity"

// MagicAvailabilityText is the source's guidance on where magic items are sold.
// "Often", "usually" and "might" leave it to the GM: no location is checked.
const MagicAvailabilityText = "Common magic items can often be bought in a town or city. Uncommon and Rare magic items are usually found only in cities, and rarer magic items might be sold only in wondrous locations, such as a city on another plane of existence."

// rarityValuesGP lists the guide values. An Artifact is priceless.
var rarityValuesGP = map[string]int64{"common": 100, "uncommon": 400, "rare": 4000, "very-rare": 40000, "legendary": 200000}

const (
	rarityArtifact    = "artifact"
	spellScrollSlug   = "spell-scroll"
	ammunitionHitKey  = "item.no-longer-magical-after-hit"
	itemConsumeKey    = "item.consume"
	healingPotionSlug = "potion-of-healing"
)

// MagicListing is one magic item variant as the catalogue records it.
type MagicListing struct {
	Identity string `json:"identity"`
	Name     string `json:"name"`
	Category string `json:"category"`
	Rarity   string `json:"rarity"`
	// Consumable is set for a potion, a scroll or a single-use item.
	Consumable bool `json:"consumable"`

	family      string
	ammunition  bool
	baseOptions []string
	excluded    []string
}

// Slug names the item in the catalogue, without its variant.
func (l MagicListing) Slug() string { return l.family }

// ItemType is the inventory type a bought copy is stored with.
func (l MagicListing) ItemType() string {
	if l.ammunition {
		return "misc"
	}
	switch l.Category {
	case "weapon", "armor":
		return l.Category
	case "staff":
		// A staff is also a Quarterstaff.
		return "weapon"
	case "potion":
		return "consumable"
	}
	return "misc"
}

// magicListings indexes the magic item batches, #225 to #246, and the Potion
// of Healing contract by variant ID.
var magicListings = sync.OnceValues(func() (map[string]MagicListing, error) {
	index := map[string]MagicListing{}
	for _, load := range []func() error{
		listMagic(index, LoadItems225), listMagic(index, LoadItems226), listMagic(index, LoadItems227), listMagic(index, LoadItems228),
		listMagic(index, LoadItems229), listMagic(index, LoadItems230), listMagic(index, LoadItems231), listMagic(index, LoadItems232),
		listMagic(index, LoadItems233), listMagic(index, LoadItems234), listMagic(index, LoadItems235), listMagic(index, LoadItems236),
		listMagic(index, LoadItems237), listMagic(index, LoadItems238), listMagic(index, LoadItems239), listMagic(index, LoadItems240),
		listMagic(index, LoadItems241), listMagic(index, LoadItems242), listMagic(index, LoadItems243), listMagic(index, LoadItems244),
		listMagic(index, LoadItems245), listMagic(index, LoadItems246),
	} {
		if err := load(); err != nil {
			return nil, err
		}
	}
	contract, err := LoadItemCatalogue()
	if err != nil {
		return nil, err
	}
	for _, f := range contract.Families {
		if f.Kind != "magic" || f.ID != "srd-5.2.1:content/items/"+healingPotionSlug {
			continue
		}
		for _, v := range f.Variants {
			index[v.ID] = MagicListing{Identity: v.ID, Name: v.Name, Category: "potion", Rarity: v.Rarity, Consumable: true, family: healingPotionSlug}
		}
	}
	return index, nil
})

func listMagic[D any](index map[string]MagicListing, load func() (ItemSourceBatch[D], error)) func() error {
	return func() error {
		batch, err := load()
		if err != nil {
			return err
		}
		for _, f := range batch.Families {
			if f.Kind == "mundane" {
				continue
			}
			for _, v := range f.Variants {
				listing := MagicListing{Identity: v.ID, Name: v.Name, Category: f.Category, Rarity: v.Rarity, family: rowSlug(v.ID),
					Consumable: f.Category == "potion" || f.Category == "scroll" || slices.Contains(v.RequiredMechanicKeys, itemConsumeKey),
					ammunition: slices.Contains(v.RequiredMechanicKeys, ammunitionHitKey) || f.Base != nil && slices.Contains(f.Base.Options, "any-ammunition")}
				if f.Base != nil {
					listing.baseOptions, listing.excluded = f.Base.Options, f.Base.Excluded
				}
				// The source names an Ioun Stone's variant only by what it gives.
				if listing.family == IounStoneID {
					listing.Name = "Ioun Stone of " + v.Name
				}
				if kinds := kindsOf[listing.family]; kinds != "" {
					listing.Name = kinds + " (" + v.Name + ")"
				}
				index[v.ID] = listing
			}
		}
		return nil
	}
}

// kindsOf are the items whose variants the source names only by their kind.
var kindsOf = map[string]string{"feather-token": "Feather Token", "figurine-of-wondrous-power": "Figurine of Wondrous Power", "horn-of-valhalla": "Horn of Valhalla"}

// ErrNoMagicListing reports an identity that is no catalogued magic item.
var ErrNoMagicListing = errors.New("this identity is no catalogued magic item")

// MagicListingFor returns the magic item variant of a catalogue variant ID.
func MagicListingFor(identity string) (MagicListing, error) {
	index, err := magicListings()
	if err != nil {
		return MagicListing{}, err
	}
	listing, ok := index[identity]
	if !ok {
		return MagicListing{}, ErrNoMagicListing
	}
	return listing, nil
}

// NeedsBase reports that the item incorporates an Equipment item.
func (l MagicListing) NeedsBase() bool { return len(l.baseOptions) > 0 }

// Incorporated returns the Equipment listing a magic item is made from. An item
// that incorporates one names it; any other item names none.
func (l MagicListing) Incorporated(base string) (*EquipmentListing, error) {
	if !l.NeedsBase() {
		if base != "" {
			return nil, fmt.Errorf("%s incorporates no Equipment item; name no base", l.Name)
		}
		return nil, nil
	}
	if base == "" {
		return nil, fmt.Errorf("name the Equipment item %s incorporates as its base", l.Name)
	}
	listing, err := EquipmentListingFor(base)
	if errors.Is(err, ErrNoEquipmentListing) {
		return nil, fmt.Errorf("the base must be a nonmagical Equipment item with a listed cost")
	}
	if err != nil {
		return nil, err
	}
	slug := rowSlug(listing.Identity)
	if slices.Contains(l.excluded, slug) || !slices.ContainsFunc(l.baseOptions, func(option string) bool { return baseAllows(option, slug, listing) }) {
		return nil, fmt.Errorf("%s cannot be made from %s", l.Name, listing.Name)
	}
	return &listing, nil
}

// baseAllows reports whether one catalogue base option admits a listing.
func baseAllows(option, slug string, listing EquipmentListing) bool {
	switch option {
	case "any-light-armor":
		return listing.armor == "light"
	case "any-medium-armor":
		return listing.armor == "medium"
	case "any-heavy-armor":
		return listing.armor == "heavy"
	case "any-simple-weapon":
		return listing.proficiency == "simple"
	case "any-martial-weapon":
		return listing.proficiency == "martial"
	case "any-melee-weapon":
		return listing.attack == "melee"
	case "any-ammunition":
		return slug == "ammunition"
	}
	return option == slug
}

// TradeName names a magic item with the Equipment it incorporates, for example
// "Armor, +1 (Plate Armor)".
func (l MagicListing) TradeName(base *EquipmentListing) string {
	if base == nil {
		return l.Name
	}
	return l.Name + " (" + base.Name + ")"
}

// MagicValueGuide is the source's help for a GM setting a price. ValueCP is
// absent where the source gives no number. It is never a price.
type MagicValueGuide struct {
	Identity   string `json:"identity"`
	Base       string `json:"base,omitempty"`
	Name       string `json:"name"`
	Rarity     string `json:"rarity"`
	Consumable bool   `json:"consumable"`
	ValueCP    int64  `json:"value_cp,omitempty"`
	// Value states the guide value, or why there is none.
	Value        string   `json:"value"`
	Availability string   `json:"availability"`
	SourceIDs    []string `json:"source_ids"`
}

// MagicGuide derives the guide value of one magic item.
func MagicGuide(identity, base string) (MagicValueGuide, error) {
	listing, err := MagicListingFor(identity)
	if err != nil {
		return MagicValueGuide{}, err
	}
	var incorporated *EquipmentListing
	if base != "" || listing.NeedsBase() {
		if incorporated, err = listing.Incorporated(base); err != nil {
			return MagicValueGuide{}, err
		}
	}
	guide := MagicValueGuide{Identity: listing.Identity, Base: base, Name: listing.TradeName(incorporated), Rarity: listing.Rarity, Consumable: listing.Consumable, Availability: MagicAvailabilityText, SourceIDs: []string{MagicValueSourceID, listing.Identity}}
	if incorporated != nil {
		guide.SourceIDs = append(guide.SourceIDs, incorporated.Identity)
	}
	switch {
	case listing.family == spellScrollSlug:
		level, ok := scrollVariantLevel(listing.Identity)
		if !ok {
			return MagicValueGuide{}, fmt.Errorf("%s has no scribing cost", listing.Name)
		}
		guide.ValueCP = 2 * scribingRows[level].CostCP
		guide.Value = FormatCoinValue(guide.ValueCP) + ", double its scribing cost of " + FormatCoinValue(scribingRows[level].CostCP)
	case listing.Rarity == rarityArtifact:
		guide.Value = "priceless"
	case listing.ammunition:
		guide.Value = "No guide value: the source does not say whether magic ammunition is a consumable, and lists ammunition's cost for a bundle."
	default:
		value, ok := rarityValuesGP[listing.Rarity]
		if !ok {
			return MagicValueGuide{}, fmt.Errorf("%s has no rarity value", listing.Name)
		}
		value *= GoldValueCP
		parts := []string{FormatCoinValue(value) + " for its rarity"}
		if listing.Consumable {
			value /= 2
			parts = []string{FormatCoinValue(value) + ", half its rarity value as a consumable"}
		}
		if incorporated != nil {
			value += incorporated.PriceCP
			parts = append(parts, FormatCoinValue(incorporated.PriceCP)+" for the "+incorporated.Name)
		}
		guide.ValueCP = value
		guide.Value = FormatCoinValue(value) + " (" + strings.Join(parts, " plus ") + ")"
	}
	return guide, nil
}

// healingPotionVariant returns a Potion of Healing contract variant.
func healingPotionVariant(identity string) (ItemVariant, bool, error) {
	contract, err := LoadItemCatalogue()
	if err != nil {
		return ItemVariant{}, false, err
	}
	for _, f := range contract.Families {
		for _, v := range f.Variants {
			if v.ID == identity {
				return v, true, nil
			}
		}
	}
	return ItemVariant{}, false, nil
}
