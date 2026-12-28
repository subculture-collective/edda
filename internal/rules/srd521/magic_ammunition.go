package srd521

import (
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Magic ammunition (SRD 5.2.1 PDF p. 209; adapted, see Attribution): Ammunition +1, +2 and +3,
// and Ammunition of Slaying.
const (
	AmmunitionBonusID     = "ammunition-1-2-or-3"
	AmmunitionOfSlayingID = "ammunition-of-slaying"
	// ItemSlaysKey is the type of creature that Ammunition of Slaying is meant for, in the
	// item's record.
	ItemSlaysKey = "srd521_slays"
	// ShotOption chooses the stack of ammunition an attack shoots, by its item ID.
	ShotOption = "shot-"
)

// MagicShot is a piece of magic ammunition, and on an attack's receipt what it did.
type MagicShot struct {
	ItemID string `json:"item_id,omitempty"`
	Item   string `json:"item"`
	// Slug is the kind of ammunition: "arrows".
	Slug  string `json:"slug"`
	Bonus int    `json:"bonus,omitempty"`
	// Slays is the creature type it is meant for.
	Slays string `json:"slays,omitempty"`
	// Save is the creature's saving throw against a piece that is meant for it, and Damage the
	// extra damage it dealt. Spent says that it is an ordinary piece now.
	Save   *SaveRoll    `json:"save,omitempty"`
	Damage *ExtraDamage `json:"damage,omitempty"`
	Spent  bool         `json:"spent,omitempty"`
}

// slaying is the item's own record: its save, its damage and its table of creature types.
var slaying = sync.OnceValue(func() *ItemSlaying {
	batch, err := LoadItems225()
	if err != nil {
		return &ItemSlaying{}
	}
	for _, f := range batch.Families {
		for _, v := range f.Variants {
			if v.Details != nil && v.Details.Slaying != nil {
				return v.Details.Slaying
			}
		}
	}
	return &ItemSlaying{}
})

// slainTypes are the creature types of the item's table, in its order.
func slainTypes() []string {
	var out []string
	for _, row := range slaying().CreatureTypes {
		out = append(out, slainType(row.CreatureType))
	}
	return out
}

// slainType is a creature type as creatures name it: the table prints "aberrations".
func slainType(printed string) string {
	if one, ok := strings.CutSuffix(printed, "ties"); ok {
		return one + "ty"
	}
	return strings.TrimSuffix(printed, "s")
}

// MagicPieces is how much magic ammunition a purchase buys: the source sells ten or twenty
// pieces, and values ten like a potion of the same rarity.
const MagicPieces = 10

// Pieces is how many pieces a purchase of the item buys, or 0 for anything but ammunition.
func (l MagicListing) Pieces() int {
	if l.ammunition {
		return MagicPieces
	}
	return 0
}

// RollsType says what the source leaves to the GM's choice or a roll on a table about an item:
// the damage type of a Ring or Armor of Resistance, what Ammunition of Slaying slays, and the
// planes of a Cubic Gate. It is "" for any other item.
func (l MagicListing) RollsType() string {
	switch rowSlug(l.Identity) {
	case RingOfResistanceID, ArmorOfResistanceID:
		return "damage type"
	case AmmunitionOfSlayingID:
		return "creature type"
	case CubicGateID:
		return "set of planes"
	case CarpetOfFlyingID:
		return "size"
	}
	if item := spellItems[l.powerID()]; item.rolls != "" {
		return item.rolls
	}
	return ""
}

// powerID is the ID by which spellItems knows the item: its family and variant, or its
// family.
func (l MagicListing) powerID() string {
	family := rowSlug(l.Identity)
	_, variant, _ := strings.Cut(strings.TrimPrefix(l.Identity, itemIdentityPrefix), "/variant/")
	if id := family + "/" + variant; IsSpellItem(id) {
		return id
	}
	return family
}

// RollType rolls that on the item's table. It returns what goes in the item's record.
func (l MagicListing) RollType(dice Dice) (map[string]any, error) {
	if rolled, err := RollContents(l.powerID(), dice); rolled != nil || err != nil {
		return rolled, err
	}
	sides := len(itemResistances)
	if rowSlug(l.Identity) == AmmunitionOfSlayingID {
		sides = slaying().TableDieSides
	}
	rolled, err := rollExtra(&AttackReceipt{}, sides, 1, dice)
	if err != nil {
		return nil, err
	}
	if rowSlug(l.Identity) != AmmunitionOfSlayingID {
		return map[string]any{ItemResistanceKey: itemResistances[rolled.Damage-1]}, nil
	}
	for _, row := range slaying().CreatureTypes {
		if rolled.Damage >= row.Min && rolled.Damage <= row.Max {
			return map[string]any{ItemSlaysKey: slainType(row.CreatureType)}, nil
		}
	}
	return nil, fmt.Errorf("the table has no row for %d", rolled.Damage)
}

// Shot is the magic ammunition an item record is. It is false for anything else, and for
// Ammunition of Slaying whose creature type nobody has set.
func (m MagicItem) Shot() (MagicShot, bool) {
	switch {
	case m.Family == AmmunitionBonusID && m.Bonus > 0:
		return MagicShot{Item: m.Name, Slug: m.Base, Bonus: m.Bonus}, true
	case m.Family == AmmunitionOfSlayingID && slices.Contains(slainTypes(), m.Slays):
		return MagicShot{Item: m.Name, Slug: m.Base, Slays: m.Slays}, true
	}
	return MagicShot{}, false
}

// OrdinaryAmmunitionName is what a kind of ammunition is called without its magic: "Arrows".
func OrdinaryAmmunitionName(slug string) string {
	if base, err := EquipmentListingFor(AmmunitionVariantPrefix + slug); err == nil {
		return base.Name
	}
	return slug
}

// ReadShot reads the magic ammunition an item record is.
func ReadShot(properties []byte) (MagicShot, bool) {
	m, ok := ReadMagicItem(properties)
	if !ok {
		return MagicShot{}, false
	}
	return m.Shot()
}

// Gives says what the piece does.
func (s MagicShot) Gives() string {
	if s.Slays != "" {
		f := slaying()
		return fmt.Sprintf("a creature of the type %s that takes its damage makes a DC %d Constitution saving throw, and takes %dd%d more Force damage on a failure or half as much on a success; that piece is then ordinary", titleWord(s.Slays), f.SaveDC, f.ExtraDamage.Dice, f.ExtraDamage.Sides)
	}
	return fmt.Sprintf("+%d to the attack and damage rolls made with it; a piece that hits is ordinary afterwards", s.Bonus)
}

// Source is the item's own entry.
func (s MagicShot) Source() string {
	if s.Slays != "" {
		return itemIdentityPrefix + AmmunitionOfSlayingID
	}
	return itemIdentityPrefix + AmmunitionBonusID
}

// SaveDC is the saving throw against Ammunition of Slaying.
func (s MagicShot) SaveDC() int { return slaying().SaveDC }

// Term is what the piece adds to an attack roll and its damage, which may be 0.
func (s *MagicShot) Term() Term {
	if s == nil || s.Bonus == 0 {
		return Term{}
	}
	return term("Magic ammunition", s.Bonus, "items/"+AmmunitionBonusID)
}

// Slay rolls the extra damage of a piece that is meant for this creature, half on a
// successful save.
func (s *MagicShot) Slay(saved bool, dice Dice) error {
	extra := slaying().ExtraDamage
	out, err := rollExtra(&AttackReceipt{}, extra.Sides, extra.Dice, dice)
	if err != nil {
		return err
	}
	if out.DamageType = "force"; saved {
		out.Damage /= 2
	}
	s.Damage = out
	return nil
}
