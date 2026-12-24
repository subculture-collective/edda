package srd521

import (
	"fmt"
	"strings"
	"sync"
)

// Buying and Selling Equipment (SRD 5.2.1 p. 89). An item is bought for its
// listed price and fetches half that price when sold. Trade goods and valuables
// keep their full value, which only a GM record states. Magic items have no
// listing here: magic_trade.go trades them only at a GM price.

const SellingSourceID = "srd-5.2.1:content/equipment/selling-equipment"

// The classes of a GM-recorded valuable. A class is never inferred from a name.
const (
	ValuableTradeGood = "trade-good"
	ValuableGem       = "gem"
	ValuableArtObject = "art-object"
)

// The directions of a GM offer: the other party sells to the character, or buys
// from the character.
const (
	OfferSells = "sells"
	OfferBuys  = "buys"
)

// EquipmentListing is one nonmagical catalogue variant and its listed price.
type EquipmentListing struct {
	Identity string `json:"identity"`
	Name     string `json:"name"`
	Category string `json:"category"`
	PriceCP  int64  `json:"price_cp"`

	// The row's printed weight; for armor, its table category; for a weapon,
	// its proficiency category and attack kind.
	gear        *ItemGear
	tool        *ItemTool
	weight      tableWeight
	armor       string
	proficiency string
	attack      string
	// component is set for a priced spell component, and componentGP its worth.
	component   *SpellComponent
	componentGP int
}

// ItemType is the inventory type a granted copy is stored with.
func (l EquipmentListing) ItemType() string {
	switch l.Category {
	case "weapon", "armor":
		return l.Category
	}
	// A focus staff is also a Quarterstaff.
	if strings.HasPrefix(l.Identity, arcaneFocusIdentity+"staff") || strings.HasPrefix(l.Identity, druidicFocusIdentity+"wooden-staff") {
		return "weapon"
	}
	return "misc"
}

// equipmentListings indexes the mundane item batches, #247 to #262, by variant
// ID. The magic-item batches and the Potion of Healing contract are not read.
var equipmentListings = sync.OnceValues(func() (map[string]EquipmentListing, error) {
	index := map[string]EquipmentListing{}
	for _, load := range []func() error{
		listEquipment(index, LoadItems247), listEquipment(index, LoadItems248), listEquipment(index, LoadItems249), listEquipment(index, LoadItems250),
		listEquipment(index, LoadItems251), listEquipment(index, LoadItems252), listEquipment(index, LoadItems253), listEquipment(index, LoadItems254),
		listEquipment(index, LoadItems255), listEquipment(index, LoadItems256), listEquipment(index, LoadItems257), listEquipment(index, LoadItems258),
		listEquipment(index, LoadItems259), listEquipment(index, LoadItems260), listEquipment(index, LoadItems261), listEquipment(index, LoadItems262),
	} {
		if err := load(); err != nil {
			return nil, err
		}
	}
	return index, nil
})

func listEquipment[D any](index map[string]EquipmentListing, load func() (ItemSourceBatch[D], error)) func() error {
	return func() error {
		batch, err := load()
		if err != nil {
			return err
		}
		values := map[string]int64{"cp": CopperValueCP, "sp": SilverValueCP, "gp": GoldValueCP}
		for _, f := range batch.Families {
			if f.Kind != "mundane" {
				continue
			}
			for _, v := range f.Variants {
				if v.Cost == nil || v.Cost.Kind != "listed" || v.Cost.Amount <= 0 || values[v.Cost.Currency] == 0 {
					continue
				}
				listing := EquipmentListing{Identity: v.ID, Name: v.Name, Category: f.Category, PriceCP: int64(v.Cost.Amount) * values[v.Cost.Currency]}
				if err := listing.readRow(v.Details); err != nil {
					return fmt.Errorf("%s: %w", v.ID, err)
				}
				index[v.ID] = listing
			}
		}
		return nil
	}
}

// ErrNoEquipmentListing reports an identity that is no listed Equipment.
var ErrNoEquipmentListing = fmt.Errorf("only nonmagical Equipment with a listed cost, or a catalogued magic item at a GM price, can be bought or sold")

// EquipmentListingFor returns the listing of a catalogue variant ID or of a
// priced spell component.
func EquipmentListingFor(identity string) (EquipmentListing, error) {
	if component, ok := componentListing(identity); ok {
		return component, nil
	}
	index, err := equipmentListings()
	if err != nil {
		return EquipmentListing{}, err
	}
	listing, ok := index[identity]
	if !ok {
		return EquipmentListing{}, ErrNoEquipmentListing
	}
	return listing, nil
}

// EquipmentIdentityForSlug names the standard variant of a one-form family, the
// identity of an item a creation build saved as srd521_id. A saved Potion of
// Healing is the basic one, the only variant a resolver accepts.
func EquipmentIdentityForSlug(slug string) string {
	if slug == "" || strings.ContainsAny(slug, ":/") {
		return ""
	}
	variant := "standard"
	if slug == healingPotionSlug {
		variant = "basic"
	}
	return "srd-5.2.1:content/items/" + slug + "/variant/" + variant
}

// SalePriceCP is half the listed cost, or all of it for a gem or art object. The
// source gives no rounding rule, so an odd number of Copper Pieces has no sale
// price.
func (l EquipmentListing) SalePriceCP() (int64, error) {
	if l.KeepsValue() {
		return l.PriceCP, nil
	}
	if l.PriceCP%2 != 0 {
		return 0, fmt.Errorf("half of %s is not a whole number of Copper Pieces and the source gives no rounding rule", FormatCoinValue(l.PriceCP))
	}
	return l.PriceCP / 2, nil
}

// SheetOffer is one open GM offer at the character's current location.
type SheetOffer struct {
	ID        string `json:"id"`
	Direction string `json:"direction"`
	Name      string `json:"name"`
	PriceCP   int64  `json:"price_cp,omitempty"`
	// Unavailable says why the offer cannot be traded now.
	Unavailable string `json:"unavailable,omitempty"`
	// Story is set when the storyteller made the offer. A trade doesn't use it
	// up.
	Story bool `json:"story,omitempty"`
}
