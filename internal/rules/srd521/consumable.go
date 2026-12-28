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
	// Poison marks a Potion of Poison, whose dice are its damage. Disguised says that whoever
	// carries it still takes it for a Potion of Healing.
	Poison, Disguised bool
}

// A Potion of Poison looks, smells and tastes like a Potion of Healing (SRD 5.2.1 PDF p. 236;
// adapted, see Attribution).
const (
	PotionOfPoisonID = "potion-of-poison"
	// FalsePotionKey marks the record of a Potion of Poison that passes for a Potion of
	// Healing. Clients never see it.
	FalsePotionKey      = "srd521_false_potion"
	PoisonPotionDC      = 13
	PoisonPotionSeconds = 3600
)

func poisonPotion(name string, disguised bool) HealingPotion {
	return HealingPotion{Name: name, Count: 4, Sides: 6, Poison: true, Disguised: disguised}
}

// Known reports a Potion of Poison whose owner knows what it is.
func (p HealingPotion) Known() bool { return p.Poison && !p.Disguised }

// FalseHealing are the name and the record keys of a Potion of Poison that nobody has
// recognized: a Potion of Healing's.
func FalseHealing() (string, map[string]any) {
	return "Potion of Healing", map[string]any{"srd521_id": healingPotionSlug, "srd521_item": HealingPotionIdentity, FalsePotionKey: true}
}

// poisonGives is what a Potion of Poison does to its drinker.
var poisonGives = fmt.Sprintf("whoever drinks it takes 4d6 Poison damage and must succeed on a DC %d Constitution saving throw or have the Poisoned condition for 1 hour; it looks, smells and tastes like a Potion of Healing", PoisonPotionDC)

// FalsePotion reports a Potion of Poison that passes for a Potion of Healing.
func FalsePotion(properties []byte) bool {
	p, ok := ReadHealingPotion(properties)
	return ok && p.Disguised
}

// KnownPoison are the record keys of a Potion of Poison that somebody has recognized.
func KnownPoison() map[string]any {
	return map[string]any{"srd521_id": PotionOfPoisonID, "srd521_item": itemIdentityPrefix + PotionOfPoisonID + "/variant/standard"}
}

// Effect says what the potion does to whoever drinks it, as its owner knows it.
func (p HealingPotion) Effect() string {
	if p.Known() {
		return fmt.Sprintf("It takes %dd%d Poison damage, and has the Poisoned condition for 1 hour unless it succeeds on a DC %d Constitution saving throw", p.Count, p.Sides, PoisonPotionDC)
	}
	if p.Poison {
		p, _ = HealingPotionFor(HealingPotionIdentity)
	}
	return "It regains " + p.Heals() + " Hit Points, up to its maximum"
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

// PotionReachFeet is how far a potion can be handed to the creature that drinks it.
const PotionReachFeet = 5

// ReadHealingPotion reads the potion of an item record, whether the story gave it, a trade
// brought it or a craft made it. A gift that names no variant is the basic potion. A Potion
// of Poison is drunk and given the same way.
func ReadHealingPotion(properties []byte) (HealingPotion, bool) {
	m, ok := ReadMagicItem(properties)
	if ok && m.Family == PotionOfPoisonID {
		return poisonPotion(m.Name, false), true
	}
	if !ok || m.Family != healingPotionSlug {
		return HealingPotion{}, false
	}
	p, err := HealingPotionFor(m.Listing.Identity)
	var hidden struct {
		False bool `json:"srd521_false_potion"`
	}
	if json.Unmarshal(properties, &hidden) == nil && hidden.False {
		return poisonPotion(p.Name, true), err == nil
	}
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
	// Poison is the damage of a Potion of Poison, Save the drinker's saving throw against the
	// Poisoned condition, and Poisoned whether it has that now.
	Poison   *ExtraDamage `json:"poison,omitempty"`
	Save     *SaveRoll    `json:"save,omitempty"`
	Poisoned bool         `json:"poisoned,omitempty"`
}

// ResolvePoisonPotion rolls the damage of a Potion of Poison.
func ResolvePoisonPotion(potion HealingPotion, hp int, dice Dice) (*HealingReceipt, error) {
	damage, err := rollExtra(&AttackReceipt{}, potion.Sides, potion.Count, dice)
	if err != nil {
		return nil, err
	}
	damage.DamageType = "poison"
	return &HealingReceipt{RulesVersion: "srd-5.2.1", Kind: ConsumableUse, Item: "Potion of Poison", Dice: []int{}, HPBefore: hp, HPAfter: hp, Poison: damage, SourceIDs: []string{itemIdentityPrefix + PotionOfPoisonID}}, nil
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
