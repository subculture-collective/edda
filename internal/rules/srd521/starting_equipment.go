package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Class starting equipment (SRD 5.2.1 PDF pp. 28, 36, 41, 47, 57, 61, 64 and
// 77; adapted, see Attribution). A character takes exactly one of the class's
// packages: two, or the Fighter's three. A package grants items and Gold Pieces only: no item is equipped by
// it, and it grants no mastery, proficiency or item effect.

const (
	// EquipmentPackageA is the class's item package; EquipmentPackageB is
	// Gold Pieces only, except for the Fighter, whose B is a second item
	// package and whose EquipmentPackageC is Gold Pieces only.
	EquipmentPackageA = "a"
	EquipmentPackageB = "b"
	EquipmentPackageC = "c"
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
	// tool is the position of the chosen instrument or tool among package A's
	// items, or 0 when the package names none.
	tool int
}

// altStartingEquipment is a second item package B, the Fighter's (PDF p. 47).
// A class that has one takes its Gold Pieces only package as C.
var altStartingEquipment = map[string]EquipmentPackage{
	"fighter": {Items: []EquipmentGrant{grant("studded-leather-armor", "Studded Leather Armor", "armor", 1), grant("scimitar", "Scimitar", "weapon", 1), grant("shortsword", "Shortsword", "weapon", 1), grant("longbow", "Longbow", "weapon", 1), grant("arrows", "Arrows", "misc", 20), grant("quiver", "Quiver", "misc", 1), grant("dungeoneers-pack", "Dungeoneer's Pack", "misc", 1)}, Gold: 11},
}

func grant(id, name, itemType string, quantity int) EquipmentGrant {
	return EquipmentGrant{ID: id, Name: name, ItemType: itemType, Quantity: quantity}
}

var classStartingEquipment = map[string]classEquipment{
	"bard":      {[]EquipmentGrant{grant("leather-armor", "Leather Armor", "armor", 1), grant("dagger", "Dagger", "weapon", 2), grant("entertainers-pack", "Entertainer's Pack", "misc", 1)}, 19, 90, 2},
	"barbarian": {[]EquipmentGrant{grant("greataxe", "Greataxe", "weapon", 1), grant("handaxe", "Handaxe", "weapon", 4), grant("explorers-pack", "Explorer's Pack", "misc", 1)}, 15, 75, 0},
	"monk":      {[]EquipmentGrant{grant("spear", "Spear", "weapon", 1), grant("dagger", "Dagger", "weapon", 5), grant("explorers-pack", "Explorer's Pack", "misc", 1)}, 11, 50, 2},
	"cleric":    {[]EquipmentGrant{grant("chain-shirt", "Chain Shirt", "armor", 1), grant("shield", "Shield", "armor", 1), grant("mace", "Mace", "weapon", 1), grant("holy-symbol", "Holy Symbol", "misc", 1), grant("priests-pack", "Priest's Pack", "misc", 1)}, 7, 110, 0},
	"druid":     {[]EquipmentGrant{grant("leather-armor", "Leather Armor", "armor", 1), grant("shield", "Shield", "armor", 1), grant("sickle", "Sickle", "weapon", 1), grant("druidic-focus-quarterstaff", "Druidic Focus (Quarterstaff)", "weapon", 1), grant("explorers-pack", "Explorer's Pack", "misc", 1), grant("herbalism-kit", "Herbalism Kit", "misc", 1)}, 9, 50, 0},
	"paladin":   {[]EquipmentGrant{grant("chain-mail", "Chain Mail", "armor", 1), grant("shield", "Shield", "armor", 1), grant("longsword", "Longsword", "weapon", 1), grant("javelin", "Javelin", "weapon", 6), grant("holy-symbol", "Holy Symbol", "misc", 1), grant("priests-pack", "Priest's Pack", "misc", 1)}, 9, 150, 0},
	"ranger":    {[]EquipmentGrant{grant("studded-leather-armor", "Studded Leather Armor", "armor", 1), grant("scimitar", "Scimitar", "weapon", 1), grant("shortsword", "Shortsword", "weapon", 1), grant("longbow", "Longbow", "weapon", 1), grant("arrows", "Arrows", "misc", 20), grant("quiver", "Quiver", "misc", 1), grant("druidic-focus-sprig-of-mistletoe", "Druidic Focus (sprig of mistletoe)", "misc", 1), grant("explorers-pack", "Explorer's Pack", "misc", 1)}, 7, 150, 0},
	"rogue":     {[]EquipmentGrant{grant("leather-armor", "Leather Armor", "armor", 1), grant("dagger", "Dagger", "weapon", 2), grant("shortsword", "Shortsword", "weapon", 1), grant("shortbow", "Shortbow", "weapon", 1), grant("arrows", "Arrows", "misc", 20), grant("quiver", "Quiver", "misc", 1), grant("thieves-tools", "Thieves' Tools", "misc", 1), grant("burglars-pack", "Burglar's Pack", "misc", 1)}, 8, 100, 0},
	"sorcerer":  {[]EquipmentGrant{grant("spear", "Spear", "weapon", 1), grant("dagger", "Dagger", "weapon", 2), grant("arcane-focus-crystal", "Arcane Focus (crystal)", "misc", 1), grant("dungeoneers-pack", "Dungeoneer's Pack", "misc", 1)}, 28, 50, 0},
	"fighter":   {[]EquipmentGrant{grant("chain-mail", "Chain Mail", "armor", 1), grant("greatsword", "Greatsword", "weapon", 1), grant("flail", "Flail", "weapon", 1), grant("javelin", "Javelin", "weapon", 8), grant("dungeoneers-pack", "Dungeoneer's Pack", "misc", 1)}, 4, 155, 0},
	"warlock":   {[]EquipmentGrant{grant("leather-armor", "Leather Armor", "armor", 1), grant("sickle", "Sickle", "weapon", 1), grant("dagger", "Dagger", "weapon", 2), grant("arcane-focus-orb", "Arcane Focus (Orb)", "misc", 1), grant("book-occult-lore", "Book (Occult Lore)", "misc", 1), grant("scholars-pack", "Scholar's Pack", "misc", 1)}, 15, 100, 0},
	"wizard":    {[]EquipmentGrant{grant("dagger", "Dagger", "weapon", 2), grant("arcane-focus-quarterstaff", "Arcane Focus (Quarterstaff)", "weapon", 1), grant("robe", "Robe", "misc", 1), grant("spellbook", "Spellbook", "misc", 1), grant("scholars-pack", "Scholar's Pack", "misc", 1)}, 5, 55, 0},
}

// StartingEquipmentPackage returns a copy of the class's package "a" or "b".
// A package that names a chosen tool is not returned for "a" here: use
// StartingEquipmentFor.
func StartingEquipmentPackage(class, id string) (EquipmentPackage, bool) {
	if equipment, ok := classStartingEquipment[class]; ok && equipment.tool != 0 && id == EquipmentPackageA {
		return EquipmentPackage{}, false
	}
	return StartingEquipmentFor(class, id, "")
}

// StartingEquipmentFor returns a copy of the class's package "a" or "b". The
// Monk's package A holds a proficient tool. The Bard's package A holds a
// Musical Instrument chosen independently of the three proficiencies.
// Every other package takes no tool.
func StartingEquipmentFor(class, id, tool string) (EquipmentPackage, bool) {
	equipment, ok := classStartingEquipment[class]
	switch {
	case ok && id == EquipmentPackageA:
		if (equipment.tool != 0) != (tool != "") || (tool != "" && !validStartingTool(class, tool)) {
			return EquipmentPackage{}, false
		}
		items := slices.Clone(equipment.items)
		if equipment.tool != 0 {
			items = slices.Insert(items, equipment.tool, grant(tool, toolName(tool), "misc", 1))
		}
		return EquipmentPackage{ID: id, Items: items, Gold: equipment.gold}, true
	case ok && id == EquipmentPackageB && tool == "" && hasAlt(class):
		alt := altStartingEquipment[class]
		return EquipmentPackage{ID: id, Items: slices.Clone(alt.Items), Gold: alt.Gold}, true
	case ok && tool == "" && id == goldPackage(class):
		items := []EquipmentGrant{}
		if class == "wizard" {
			// The spellbook comes with the class, not with package A.
			items = append(items, grant(SpellbookID, "Spellbook", "misc", 1))
		}
		return EquipmentPackage{ID: id, Items: items, Gold: equipment.other}, true
	}
	return EquipmentPackage{}, false
}

func validStartingTool(class, tool string) bool {
	return (class == "monk" && slices.Contains(monkTools, tool)) || (class == "bard" && slices.Contains(bardInstruments, tool))
}

func hasAlt(class string) bool {
	_, ok := altStartingEquipment[class]
	return ok
}

// goldPackage is the ID of the class's Gold Pieces only package.
func goldPackage(class string) string {
	if hasAlt(class) {
		return EquipmentPackageC
	}
	return EquipmentPackageB
}

// StartingEquipmentIDs lists the class's package IDs in order: a and b, or a,
// b and c for the Fighter.
func StartingEquipmentIDs(class string) []string {
	_, ok := classStartingEquipment[class]
	switch {
	case !ok:
		return nil
	case hasAlt(class):
		return []string{EquipmentPackageA, EquipmentPackageB, EquipmentPackageC}
	}
	return []string{EquipmentPackageA, EquipmentPackageB}
}

// toolName is a tool's display name: Artisan's Tools and Cook's Utensils take
// a possessive ("smiths-tools" is "Smith's Tools").
func toolName(id string) string {
	words := strings.Split(id, "-")
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	if slices.Contains([]string{"Tools", "Supplies", "Utensils"}, words[len(words)-1]) {
		words[0] = strings.TrimSuffix(words[0], "s") + "'s"
	}
	return strings.Join(words, " ")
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
