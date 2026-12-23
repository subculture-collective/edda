package srd521

import (
	"encoding/json"
	"fmt"
)

// ConsumableUse drinks a Potion of Healing or gives it to a creature.
const ConsumableUse = "consumable-use"

// HealingPotion is one kind of Potion of Healing: the basic one, or a greater,
// superior or supreme one.
type HealingPotion struct {
	Name                string
	Count, Sides, Bonus int
}

// Heals is the potion's healing roll, such as "2d4 + 2".
func (p HealingPotion) Heals() string { return fmt.Sprintf("%dd%d + %d", p.Count, p.Sides, p.Bonus) }

// HealingPotionFor is the potion of a catalogue variant ID.
func HealingPotionFor(identity string) (HealingPotion, error) {
	v, found, err := healingPotionVariant(identity)
	if err != nil {
		return HealingPotion{}, err
	}
	if !found || v.Healing == nil {
		return HealingPotion{}, fmt.Errorf("this identity is no Potion of Healing")
	}
	return HealingPotion{Name: v.Name, Count: v.Healing.Dice, Sides: v.Healing.Sides, Bonus: v.Healing.Bonus}, nil
}

// ReadHealingPotion reads the potion an item record saved as srd521_id. One
// that names no variant is the basic potion. A bought potion has no srd521_id
// and its own checks.
func ReadHealingPotion(properties []byte) (HealingPotion, bool) {
	var record struct {
		ID string `json:"srd521_id"`
	}
	if json.Unmarshal(properties, &record) != nil || record.ID != healingPotionSlug {
		return HealingPotion{}, false
	}
	m, ok := ReadMagicItem(properties)
	if !ok {
		return HealingPotion{}, false
	}
	p, err := HealingPotionFor(m.Listing.Identity)
	return p, err == nil
}

// HealingReceipt records dice, capped HP and the exact inventory cost.
type HealingReceipt struct {
	RulesVersion   string   `json:"rules_version"`
	Kind           string   `json:"kind"`
	ItemID         string   `json:"item_id"`
	Item           string   `json:"item"`
	TargetID       string   `json:"target_id"`
	Target         string   `json:"target"`
	Dice           []int    `json:"dice"`
	Bonus          int      `json:"bonus"`
	RolledHealing  int      `json:"rolled_healing"`
	Healing        int      `json:"healing"`
	HPBefore       int      `json:"hp_before"`
	HPAfter        int      `json:"hp_after"`
	QuantityBefore int      `json:"quantity_before"`
	QuantityAfter  int      `json:"quantity_after"`
	SourceIDs      []string `json:"source_ids"`
}

// ResolveHealingPotion rolls a potion's healing, capped at Max HP. Quantity is
// revalidated and decremented by the transactional engine caller.
func ResolveHealingPotion(potion HealingPotion, hp, maxHP int, dice Dice) (*HealingReceipt, error) {
	return resolveHealingPotion(potion, hp, maxHP, 1, dice)
}

// resolveHealingPotion heals a target with at least minHP Hit Points.
func resolveHealingPotion(potion HealingPotion, hp, maxHP, minHP int, dice Dice) (*HealingReceipt, error) {
	if hp < minHP || maxHP < hp || maxHP < 1 || dice == nil || potion.Count < 1 {
		return nil, fmt.Errorf("conscious target and dice required")
	}
	r := &HealingReceipt{RulesVersion: "srd-5.2.1", Kind: ConsumableUse, Item: potion.Name, Bonus: potion.Bonus, RolledHealing: potion.Bonus, HPBefore: hp, SourceIDs: []string{prefix + "items/potion-of-healing", prefix + "damage/healing"}}
	for range potion.Count {
		v := dice.Intn(potion.Sides)
		if v < 0 || v >= potion.Sides {
			return nil, fmt.Errorf("invalid d%d", potion.Sides)
		}
		r.Dice = append(r.Dice, v+1)
		r.RolledHealing += v + 1
	}
	r.HPAfter = min(maxHP, hp+r.RolledHealing)
	r.Healing = r.HPAfter - hp
	return r, nil
}
