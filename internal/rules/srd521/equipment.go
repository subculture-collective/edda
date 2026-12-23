package srd521

import (
	"fmt"
	"slices"
	"strings"
)

const EquipmentEquip = "equipment-equip"
const EquipmentRemove = "equipment-remove"

// IsEquipment identifies the two explicit, nonmagical fixture mutations.
func IsEquipment(kind string) bool { return kind == EquipmentEquip || kind == EquipmentRemove }

// ArmorTraining lists the armor categories a character is trained in: the
// class's own, plus those of a Protector Cleric or a Warden Druid.
func ArmorTraining(b *Build) []string {
	if b == nil {
		return nil
	}
	traits := classTraitTable[b.Class]
	orders := []string{}
	if f := b.Features; f != nil {
		orders = append(orders, f.DivineOrder, f.PrimalOrder)
	}
	if b.Casting != nil && b.Casting.Choices != nil {
		orders = append(orders, b.Casting.Choices.DivineOrder)
	}
	trained := slices.Clone(traits.armor)
	for _, order := range orders {
		trained = append(trained, traits.orders[strings.ToLower(order)].armor...)
	}
	return trained
}

// HeavyArmorTraining comes only from supported class choices, never item stats.
func HeavyArmorTraining(b *Build) bool { return slices.Contains(ArmorTraining(b), "heavy") }

// IsWearable reports an srd521_id the equipment action can change: a row of
// the pinned Armor table, or the Shield.
func IsWearable(id string) bool {
	_, suit := lookupArmor(id)
	return suit || id == "shield"
}

// EquipmentReceipt records the authoritative build change and elapsed campaign time.
// Source-derived values are adapted from SRD 5.2.1 p. 92; see Attribution.
type EquipmentReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	ItemID       string `json:"item_id"`
	Equipment    string `json:"equipment"`
	// Held names a weapon, focus or spellbook taken in hand or put away. It is
	// empty for armor and a Shield.
	Held string `json:"held,omitempty"`
	// Name names magic armor or a worn magic item. It is empty for ordinary
	// armor and an ordinary Shield, which Equipment names.
	Name           string `json:"name,omitempty"`
	EquippedBefore bool   `json:"equipped_before"`
	EquippedAfter  bool   `json:"equipped_after"`
	ACBefore       int    `json:"ac_before"`
	ACAfter        int    `json:"ac_after"`
	// SpeedBefore and SpeedAfter are set when the sheet derives a Speed.
	SpeedBefore int            `json:"speed_before,omitempty"`
	SpeedAfter  int            `json:"speed_after,omitempty"`
	TimeBefore  int            `json:"time_before"`
	TimeAfter   int            `json:"time_after"`
	Expired     *Concentration `json:"expired,omitempty"`
	SourceIDs   []string       `json:"source_ids"`
}

var armorTrainingNames = map[string]string{"light": "Light armor", "medium": "Medium armor", "heavy": "Heavy armor", "shields": "Shield"}

// ChangeEquipment mutates only a detached supported build. Inventory/hand
// validation and atomic persistence belong to the shared game/engine boundary.
func ChangeEquipment(b *Build, kind, item string, equipped bool, now int) (*EquipmentReceipt, error) {
	if b == nil || !IsEquipment(kind) || now < 0 || equipped == (kind == EquipmentEquip) || !IsWearable(item) {
		return nil, fmt.Errorf("unavailable equipment change")
	}
	// The isolated Barbarian fixture can only remove its chain mail.
	doffing := b.Barbarian != nil && kind == EquipmentRemove && item == "chain-mail"
	if b.Class == "barbarian" && b.Features == nil && !doffing {
		return nil, fmt.Errorf("%s", barbarianDonReason)
	}
	// A bound Armor Class can't follow what is worn. The Barbarian, Warlock and
	// Fighter records derive theirs whatever they bind.
	if f := b.Features; f != nil && f.ArmorClass != 0 && f.FighterChoices == nil && b.Class != "barbarian" && b.Class != "warlock" {
		return nil, playerError("This character's saved record fixes its Armor Class, so armor and Shields can't be changed.")
	}
	if ActiveWildShape(b, now) != nil {
		return nil, playerError("Leave Wild Shape before changing armor or a Shield.")
	}
	suit, isSuit := lookupArmor(item)
	category, seconds := "shields", 6 // One Utilize action, accounted as one six-second fixture interval outside combat.
	if isSuit {
		category, seconds = suit.ArmorCategory, suit.DonDoff.DoffMinutes*60
		if kind == EquipmentEquip {
			seconds = suit.DonDoff.DonMinutes * 60
		}
	}
	// Taking armor off needs no training. The penalties for wearing armor
	// without training or the required Strength are not modelled, so it can't
	// be put on.
	if kind == EquipmentEquip {
		if !slices.Contains(ArmorTraining(b), category) {
			return nil, playerError("This character has no " + armorTrainingNames[category] + " training; only trained armor can be put on.")
		}
		if isSuit && b.Abilities["strength"] < suit.StrengthRequirement {
			return nil, playerError(fmt.Sprintf("This armor needs Strength %d; the reduced Speed for less is not supported.", suit.StrengthRequirement))
		}
	}
	if isSuit && equipped && b.Armor != item || isSuit && !equipped && b.Armor != "none" || !isSuit && b.Shield != equipped {
		return nil, fmt.Errorf("equipment and build disagree; one suit of armor is worn at a time")
	}
	r := &EquipmentReceipt{RulesVersion: "srd-5.2.1", Kind: kind, Equipment: item, EquippedBefore: equipped, EquippedAfter: !equipped, TimeBefore: now, TimeAfter: now + seconds, SourceIDs: []string{prefix + "armor/" + item}}
	if b.Class == "warlock" {
		r.SourceIDs = append(r.SourceIDs, prefix+"warlock/core-traits")
	}
	if isSuit {
		b.Armor = "none"
		if !equipped {
			b.Armor = item
		}
	} else {
		b.Shield = !equipped
	}
	if b.Casting != nil && b.Casting.Concentration != nil && b.Casting.Concentration.ExpiresAt <= r.TimeAfter {
		r.Expired = b.Casting.Concentration
		b.Casting.Concentration = nil
		r.SourceIDs = append(r.SourceIDs, prefix+"rules-glossary/concentration")
	}
	return r, nil
}
