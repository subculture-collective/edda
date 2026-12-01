package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Class starting equipment (SRD 5.2.1 PDF pp. 28, 36, 41, 57, 64 and 77;
// adapted, see Attribution). A character takes exactly one of the class's two
// packages. A package grants items and Gold Pieces only: no item is equipped by
// it, and it grants no mastery, proficiency or item effect.

const (
	// EquipmentPackageA is the class's item package; EquipmentPackageB is
	// Gold Pieces only.
	EquipmentPackageA = "a"
	EquipmentPackageB = "b"
)

// EquipmentGrant is one inventory record a package adds. ID is the catalogue's
// equipment slug.
type EquipmentGrant struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ItemType string `json:"item_type"`
	Quantity int    `json:"quantity"`
}

// EquipmentPackage is one of a class's two starting equipment alternatives.
type EquipmentPackage struct {
	ID    string           `json:"id"`
	Items []EquipmentGrant `json:"items"`
	Gold  int              `json:"gold"`
}

type classEquipment struct {
	items       []EquipmentGrant
	gold, other int // Gold Pieces of package A and of package B.
}

func grant(id, name, itemType string, quantity int) EquipmentGrant {
	return EquipmentGrant{ID: id, Name: name, ItemType: itemType, Quantity: quantity}
}

var classStartingEquipment = map[string]classEquipment{
	"barbarian": {[]EquipmentGrant{grant("greataxe", "Greataxe", "weapon", 1), grant("handaxe", "Handaxe", "weapon", 4), grant("explorers-pack", "Explorer's Pack", "misc", 1)}, 15, 75},
	"cleric":    {[]EquipmentGrant{grant("chain-shirt", "Chain Shirt", "armor", 1), grant("shield", "Shield", "armor", 1), grant("mace", "Mace", "weapon", 1), grant("holy-symbol", "Holy Symbol", "misc", 1), grant("priests-pack", "Priest's Pack", "misc", 1)}, 7, 110},
	"druid":     {[]EquipmentGrant{grant("leather-armor", "Leather Armor", "armor", 1), grant("shield", "Shield", "armor", 1), grant("sickle", "Sickle", "weapon", 1), grant("druidic-focus-quarterstaff", "Druidic Focus (Quarterstaff)", "weapon", 1), grant("explorers-pack", "Explorer's Pack", "misc", 1), grant("herbalism-kit", "Herbalism Kit", "misc", 1)}, 9, 50},
	"ranger":    {[]EquipmentGrant{grant("studded-leather-armor", "Studded Leather Armor", "armor", 1), grant("scimitar", "Scimitar", "weapon", 1), grant("shortsword", "Shortsword", "weapon", 1), grant("longbow", "Longbow", "weapon", 1), grant("arrows", "Arrows", "misc", 20), grant("quiver", "Quiver", "misc", 1), grant("druidic-focus-sprig-of-mistletoe", "Druidic Focus (sprig of mistletoe)", "misc", 1), grant("explorers-pack", "Explorer's Pack", "misc", 1)}, 7, 150},
	"sorcerer":  {[]EquipmentGrant{grant("spear", "Spear", "weapon", 1), grant("dagger", "Dagger", "weapon", 2), grant("arcane-focus-crystal", "Arcane Focus (crystal)", "misc", 1), grant("dungeoneers-pack", "Dungeoneer's Pack", "misc", 1)}, 28, 50},
	"wizard":    {[]EquipmentGrant{grant("dagger", "Dagger", "weapon", 2), grant("arcane-focus-quarterstaff", "Arcane Focus (Quarterstaff)", "weapon", 1), grant("robe", "Robe", "misc", 1), grant("spellbook", "Spellbook", "misc", 1), grant("scholars-pack", "Scholar's Pack", "misc", 1)}, 5, 55},
}

// StartingEquipmentPackage returns a copy of the class's package "a" or "b".
func StartingEquipmentPackage(class, id string) (EquipmentPackage, bool) {
	equipment, ok := classStartingEquipment[class]
	switch {
	case ok && id == EquipmentPackageA:
		return EquipmentPackage{ID: id, Items: slices.Clone(equipment.items), Gold: equipment.gold}, true
	case ok && id == EquipmentPackageB:
		return EquipmentPackage{ID: id, Items: []EquipmentGrant{}, Gold: equipment.other}, true
	}
	return EquipmentPackage{}, false
}

// Summary lists every item with its quantity, then the Gold Pieces.
func (p EquipmentPackage) Summary() string {
	parts := make([]string, 0, len(p.Items)+1)
	for _, item := range p.Items {
		if item.Quantity > 1 {
			parts = append(parts, fmt.Sprintf("%s (%d)", item.Name, item.Quantity))
		} else {
			parts = append(parts, item.Name)
		}
	}
	parts = append(parts, fmt.Sprintf("%d GP", p.Gold))
	return strings.Join(parts, ", ")
}
