package srd521

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

// MagicGift is a magic item the storyteller can hand a character.
type MagicGift struct {
	Item       MagicItem
	Properties map[string]any
}

// Permanent reports a magic item that isn't used up.
func (g MagicGift) Permanent() bool { return !g.Item.Listing.Consumable }

// magicGiftLevels is the character level from which the storyteller can give
// each rarity. The source names no levels: they are Edda's own.
var magicGiftLevels = map[string]int{"common": 1, "uncommon": 1, "rare": 5, "very-rare": 11, "legendary": 17}

// FromLevel is the lowest character level the storyteller gives the item to.
func (g MagicGift) FromLevel() int { return magicGiftLevels[g.Item.Listing.Rarity] }

// Rarity is the item's rarity in words: "very rare".
func (g MagicGift) Rarity() string { return strings.ReplaceAll(g.Item.Listing.Rarity, "-", " ") }

// magicGifts are the magic items Edda plays, by the key of every name for
// them. A basic Potion of Healing is ordinary goods and isn't among them.
var magicGifts = sync.OnceValues(func() (map[string]MagicGift, error) {
	listings, err := magicListings()
	if err != nil {
		return nil, err
	}
	equipment, err := equipmentListings()
	if err != nil {
		return nil, err
	}
	gifts := map[string]MagicGift{}
	add := func(properties map[string]any, base EquipmentListing) error {
		record, err := json.Marshal(properties)
		if err != nil {
			return err
		}
		item, ok := ReadMagicItem(record)
		if !ok || !item.Playable() {
			return nil
		}
		properties["srd521_id"] = item.Slug()
		spellings := []string{item.Name}
		if item.Base == "" && item.Resistance == "" {
			spellings = append(spellings, item.Listing.Name)
		}
		for _, alias := range equipmentAliases[base.Name] {
			spellings = append(spellings, strings.Replace(item.Name, base.Name, alias, 1))
		}
		if one, other, both := strings.Cut(item.Variant, "-or-"); both && item.Family == GiantStrengthBeltID {
			spellings = append(spellings, "Belt of "+one+" Giant Strength", "Belt of "+other+" Giant Strength")
		}
		for _, spelling := range spellings {
			key := EquipmentNameKey(spelling)
			if taken, ok := gifts[key]; ok && taken.Item.Name != item.Name {
				return fmt.Errorf("%s and %s share the name %q", taken.Item.Name, item.Name, key)
			}
			gifts[key] = MagicGift{item, properties}
		}
		return nil
	}
	for _, listing := range listings {
		if listing.Rarity == "common" || magicGiftLevels[listing.Rarity] == 0 {
			continue
		}
		bases := []EquipmentListing{{}}
		if listing.NeedsBase() {
			bases = slices.DeleteFunc(slices.Collect(maps.Values(equipment)), func(base EquipmentListing) bool {
				_, err := listing.Incorporated(base.Identity)
				return err != nil
			})
		}
		types := []string{""}
		if family := rowSlug(listing.Identity); family == RingOfResistanceID || family == ArmorOfResistanceID {
			types = itemResistances
		}
		for _, base := range bases {
			for _, resists := range types {
				properties := map[string]any{"srd521_item": listing.Identity}
				if base.Identity != "" {
					properties["srd521_base"] = base.Identity
				}
				if resists != "" {
					properties[ItemResistanceKey] = resists
				}
				if err := add(properties, base); err != nil {
					return nil, err
				}
			}
		}
	}
	return gifts, nil
})

// MagicGiftNamed finds the magic item a name means: one Edda plays and the
// storyteller can give. found is false for a name of nothing magic; a magic
// item Edda doesn't play is an error.
func MagicGiftNamed(name string) (gift MagicGift, found bool, err error) {
	gifts, err := magicGifts()
	if err != nil {
		return MagicGift{}, false, err
	}
	key := EquipmentNameKey(name)
	if gift, ok := gifts[key]; ok {
		gift.Properties = maps.Clone(gift.Properties)
		return gift, true, nil
	}
	listings, err := magicListings()
	if err != nil {
		return MagicGift{}, false, err
	}
	for _, listing := range listings {
		family, _, _ := strings.Cut(listing.Name, " (")
		if listing.family == healingPotionSlug || key != EquipmentNameKey(listing.Name) && key != EquipmentNameKey(family) {
			continue
		}
		switch rowSlug(listing.Identity) {
		case RingOfResistanceID, ArmorOfResistanceID:
			return MagicGift{}, true, fmt.Errorf("name the damage type of %s, such as Ring of Fire Resistance or Chain Mail of Cold Resistance", listing.Name)
		case GiantStrengthBeltID:
			return MagicGift{}, true, fmt.Errorf("name the giant, such as Belt of Hill Giant Strength")
		case magicWeaponFamily, magicArmorFamily:
			return MagicGift{}, true, fmt.Errorf("name what it is made from, such as +1 Longsword or +1 Chain Mail")
		}
		return MagicGift{}, true, fmt.Errorf("Edda doesn't play the %s yet, so it can't be given", listing.Name)
	}
	return MagicGift{}, false, nil
}

// PlayedMagicItems names the magic items the storyteller can give, for its
// tool.
const PlayedMagicItems = "+1, +2 or +3 and a weapon, a suit of armor or Shield (+1 Longsword); Greater, Superior or Supreme Healing Potion; Cloak of Protection; Gauntlets of Ogre Power; Headband of Intellect; Ring of Jumping; Wand of Magic Detection; Wand of Magic Missiles; Bracers of Defense; Ring of Protection; Ring of Fire Resistance or armor such as Chain Mail of Fire Resistance, with any damage type but Bludgeoning, Piercing or Slashing; Belt of Hill Giant Strength, or of Frost, Stone, Fire, Cloud or Storm Giant Strength"
