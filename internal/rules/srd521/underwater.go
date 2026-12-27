package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Underwater Combat (SRD 5.2.1 p. 16) and swimming (p. 189). See docs/underwater-combat.md.

// The water a fight under water takes place in. A strong current disperses what floats
// in it, such as an Octopus's ink.
const (
	CalmWater     = "calm"
	StrongCurrent = "strong-current"
)

// Water lists the kinds of water.
func Water() []string { return []string{CalmWater, StrongCurrent} }

// What the water does to an attack roll.
const (
	WaterMeleeDisadvantage  = "melee weapon underwater without a Swim Speed"
	WaterRangedDisadvantage = "ranged attack with a weapon underwater"
	UnderwaterSource        = prefix + "combat/underwater-combat"
	SwimmingSource          = prefix + "rules-glossary/swimming"
)

// WaterDisadvantage is the Disadvantage that water gives an attack roll with a weapon,
// or "". A melee attack is spared when the attacker has a Swim Speed or the weapon
// deals Piercing damage.
func WaterDisadvantage(melee, swims bool, damageType string) string {
	switch {
	case !melee:
		return WaterRangedDisadvantage
	case swims || damageType == "piercing":
		return ""
	}
	return WaterMeleeDisadvantage
}

// CiteWater adds the source of the Disadvantage that water gave an attack.
func (r *AttackReceipt) CiteWater() {
	if r != nil && slices.ContainsFunc(r.Disadvantage, func(reason string) bool {
		return reason == WaterMeleeDisadvantage || reason == WaterRangedDisadvantage
	}) {
		r.SourceIDs = append(r.SourceIDs, UnderwaterSource)
	}
}

// WaterOutOfRange says why nobody makes a ranged attack with w at distance feet
// underwater, or "": beyond the weapon's normal range it always misses.
func WaterOutOfRange(w Weapon, distance int) string {
	if !w.Ranged() && !w.Thrown || distance <= w.Range.NormalFeet {
		return ""
	}
	return fmt.Sprintf("Underwater the %s always misses beyond its normal range of %d feet.", w.Name, w.Range.NormalFeet)
}

// WaterResistance is the Resistance to Fire damage that anything underwater has.
func WaterResistance() ResistanceSource {
	return ResistanceSource{ID: "underwater-fire", DamageType: "fire", Name: "underwater", Origin: UnderwaterSource, Ends: "when it leaves the water"}
}

// weaponWords are the words by which a stat block names the weapon of an attack, among
// them what giants and apes throw.
var weaponWords = []string{
	"axe", "battleaxe", "blade", "boulder", "bow", "chain", "club", "crossbow", "cudgel", "dagger", "flail", "fork", "glaive", "greataxe", "greatclub",
	"greatsword", "halberd", "hammer", "handaxe", "javelin", "lance", "longbow", "longsword", "mace", "maul", "morningstar", "pike", "pistol",
	"quarterstaff", "rapier", "rock", "scimitar", "shortbow", "shortsword", "sickle", "sling", "spear", "staff", "sword", "trash", "trident",
	"warhammer", "whip",
}

// ByWeapon reports an attack of a stat block that is made with a weapon, and not with
// the creature's own body or by magic. The source only names them.
func (a MonsterAction) ByWeapon() bool {
	return a.Attack != nil && slices.ContainsFunc(strings.Fields(strings.ToLower(a.Name)), func(word string) bool { return slices.Contains(weaponWords, word) })
}

// WaterHinders is WaterDisadvantage for an attack of a stat block.
func (a MonsterAction) WaterHinders(swims bool) string {
	if !a.ByWeapon() {
		return ""
	}
	return WaterDisadvantage(a.Attack.Kind == "melee", swims, a.Attack.DamageType)
}
