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
func (g MagicGift) Permanent() bool {
	_, ammunition := g.Item.Shot()
	return !g.Item.Listing.Consumable && !ammunition
}

// magicGiftLevels is the character level from which the storyteller can give
// each rarity. The source names no levels: they are Edda's own.
var magicGiftLevels = map[string]int{"common": 1, "uncommon": 1, "rare": 5, "very-rare": 11, "legendary": 17, rarityArtifact: 17}

// FromLevel is the lowest character level the storyteller gives the item to.
func (g MagicGift) FromLevel() int { return magicGiftLevels[g.Item.Listing.Rarity] }

// Rarity is the item's rarity in words: "very rare".
func (g MagicGift) Rarity() string { return strings.ReplaceAll(g.Item.Listing.Rarity, "-", " ") }

// listedSpells are the spells of every class's printed list, each once.
var listedSpells = sync.OnceValue(func() []ClassSpell {
	seen := map[string]bool{}
	var out []ClassSpell
	for _, class := range []string{"bard", "cleric", "druid", "paladin", "ranger", "sorcerer", "warlock", "wizard"} {
		for _, spell := range ClassSpellList(class) {
			if !seen[spell.ID] {
				seen[spell.ID] = true
				out = append(out, spell)
			}
		}
	}
	return out
})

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
		if item.Scroll != nil {
			label := strings.TrimPrefix(item.Name, SpellScrollItem)
			spellings = append(spellings, "Scroll"+label)
		} else if item.Base == "" && item.Resistance == "" {
			spellings = append(spellings, item.Listing.Name)
		}
		if shot, ok := item.Shot(); ok {
			// One piece: "+1 Arrow", "Arrow of Dragon Slaying".
			spellings = append(spellings, strings.Replace(item.Name, base.Name, strings.TrimSuffix(base.Name, "s"), 1))
			if shot.Slays != "" {
				spellings = append(spellings, base.Name+" of Slaying ("+shot.Slays+")")
			}
		}
		if item.Family == LuckstoneID {
			spellings = append(spellings, "Luckstone", "Stone of Good Luck")
		}
		for _, alias := range equipmentAliases[base.Name] {
			spellings = append(spellings, strings.Replace(item.Name, base.Name, alias, 1))
		}
		if one, other, both := strings.Cut(item.Variant, "-or-"); both && (item.Family == GiantStrengthBeltID || item.Family == PotionOfGiantStrengthID) {
			kind, _, _ := strings.Cut(item.Name, " of ")
			spellings = append(spellings, kind+" of "+one+" Giant Strength", kind+" of "+other+" Giant Strength")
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
	for _, spell := range listedSpells() {
		if ItemCastGap(spell.ID) != "" {
			continue
		}
		variant := "cantrip"
		if spell.Level > 0 {
			variant = fmt.Sprintf("level-%d", spell.Level)
		}
		properties := map[string]any{"srd521_item": spellScrollVariant + variant, ItemScrollKey: map[string]any{"spell": spell.ID, "level": spell.Level}}
		if err := add(properties, EquipmentListing{}); err != nil {
			return nil, err
		}
	}
	for _, listing := range listings {
		if listing.Rarity == "common" && listing.family == healingPotionSlug || magicGiftLevels[listing.Rarity] == 0 {
			continue
		}
		bases := []EquipmentListing{{}}
		if listing.NeedsBase() {
			bases = slices.DeleteFunc(slices.Collect(maps.Values(equipment)), func(base EquipmentListing) bool {
				_, err := listing.Incorporated(base.Identity)
				return err != nil
			})
		}
		types, key := []string{""}, ItemResistanceKey
		switch rowSlug(listing.Identity) {
		case AmmunitionOfSlayingID:
			types, key = slainTypes(), ItemSlaysKey
		case RingOfResistanceID, ArmorOfResistanceID:
			types = itemResistances
		case PotionOfResistanceID:
			types = append(types, itemResistances...)
		}
		for _, base := range bases {
			for _, kind := range types {
				properties := map[string]any{"srd521_item": listing.Identity}
				if base.Identity != "" {
					properties["srd521_base"] = base.Identity
				}
				if kind != "" {
					properties[key] = kind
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
	for _, spell := range listedSpells() {
		if key == EquipmentNameKey(SpellScrollItem+" of "+spell.Name) || key == EquipmentNameKey("Scroll of "+spell.Name) {
			return MagicGift{}, true, fmt.Errorf("Edda doesn't play a scroll of %s yet, so it can't be given", spell.Name)
		}
	}
	for _, listing := range listings {
		family, _, _ := strings.Cut(listing.Name, " (")
		if listing.family == healingPotionSlug || key != EquipmentNameKey(listing.Name) && key != EquipmentNameKey(family) {
			continue
		}
		if kindsOf[listing.family] == family && key != EquipmentNameKey(listing.Name) {
			return MagicGift{}, true, fmt.Errorf("name the kind, such as %s", listing.Name)
		}
		switch rowSlug(listing.Identity) {
		case RingOfResistanceID, ArmorOfResistanceID:
			return MagicGift{}, true, fmt.Errorf("name the damage type of %s, such as Ring of Fire Resistance or Chain Mail of Cold Resistance", listing.Name)
		case GiantStrengthBeltID:
			return MagicGift{}, true, fmt.Errorf("name the giant, such as Belt of Hill Giant Strength")
		case PotionOfGiantStrengthID:
			return MagicGift{}, true, fmt.Errorf("name the giant, such as Potion of Hill Giant Strength")
		case AmmunitionBonusID:
			return MagicGift{}, true, fmt.Errorf("name the ammunition, such as +1 Arrows")
		case AmmunitionOfSlayingID:
			return MagicGift{}, true, fmt.Errorf("name the ammunition and what it slays, such as Arrows of Dragon Slaying")
		case SpellScrollID:
			return MagicGift{}, true, fmt.Errorf("name the scroll's spell, such as Spell Scroll of Fireball")
		case MagicWeaponFamily, magicArmorFamily:
			return MagicGift{}, true, fmt.Errorf("name what it is made from, such as +1 Longsword or +1 Chain Mail")
		}
		if example := weaponItemExample(listing.family); example != "" {
			return MagicGift{}, true, fmt.Errorf("name the weapon it is, such as %s", example)
		}
		return MagicGift{}, true, fmt.Errorf("Edda doesn't play the %s yet, so it can't be given", listing.Name)
	}
	return MagicGift{}, false, nil
}

// PlayedMagicItems names the magic items the storyteller can give, for its
// tool.
func PlayedMagicItems() string {
	names := []string{
		"+1, +2 or +3 and a weapon, a suit of armor, a Shield or Wand of the War Mage (+1 Longsword)", "Mithral or Adamantine and a suit of armor (Mithral Chain Mail)", "Ring of Fire Resistance or armor such as Chain Mail of Fire Resistance, with any damage type but Bludgeoning, Piercing or Slashing",
		"Greater, Superior or Supreme Healing Potion", "Spell Scroll of Fireball or of another spell on the character's own class list, which a spellcaster can cast once", "Belt or Potion of Hill Giant Strength, or of Frost, Stone, Fire, Cloud or Storm Giant Strength", "Potion of Resistance, whose damage type is rolled when it is drunk, or Potion of Fire Resistance or of another type",
		"+1, +2 or +3 and a kind of ammunition (+1 Arrows), or Arrows of Dragon Slaying, with another kind of ammunition or creature type, up to 20 pieces",
		"a named weapon: " + weaponItemNames() + ", or the same with another weapon the item can be made from",
	}
	gifts, _ := magicGifts()
	single := map[string]bool{}
	for _, gift := range gifts {
		item := gift.Item
		_, potion := item.potion()
		if item.Name == item.Listing.Name && (gift.Permanent() || potion && item.Family != PotionOfResistanceID) && item.Family != GiantStrengthBeltID && item.Family != MagicWeaponFamily {
			single[item.Name] = true
		}
	}
	return strings.Join(append(names, slices.Sorted(maps.Keys(single))...), "; ")
}
