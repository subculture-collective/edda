package srd521

import (
	"cmp"
	"strings"
)

// What the magic items a character wears change about it in a fight (SRD 5.2.1 "Magic
// Items A-Z", pp. 209-248; adapted, see Attribution). A fight keeps it on the
// character's actor and reads it again after each action.
const (
	BootsOfSpeedID        = "boots-of-speed"
	CloakOfDisplacementID = "cloak-of-displacement"

	// These label what the cloak, the boots and the robe do to an attack roll against
	// their wearer.
	DisplacementDisadvantage = "Cloak of Displacement"
	SpeedBootsDisadvantage   = "Boots of Speed"
	ShimmerDisadvantage      = "Robe of Scintillating Colors"
)

// WornMagic is what one character's items do in a fight.
type WornMagic struct {
	// IceWalk says ice and snow don't slow the wearer.
	IceWalk bool `json:"ice_walk,omitempty"`
	// Unnoticed names the item that gives checks to notice the wearer Disadvantage.
	Unnoticed string `json:"unnoticed,omitempty"`
	// Displaced says attack rolls against the wearer have Disadvantage, and Quick
	// that its Speed is doubled and Opportunity Attacks against it have Disadvantage.
	Displaced bool `json:"displaced,omitempty"`
	Quick     bool `json:"quick,omitempty"`
}

// ReadWornMagic is what the character's items do at campaign second now.
func ReadWornMagic(stats []byte, now int) WornMagic {
	var m WornMagic
	_, m.IceWalk = wornNow(stats, now, func(i wornItem) bool { return i.effect.iceWalk })
	unnoticed, _ := wornNow(stats, now, func(i wornItem) bool { return i.effect.elusive })
	m.Unnoticed = unnoticed.Name
	_, m.Displaced = wornNow(stats, now, func(i wornItem) bool { return i.effect.displaces })
	if boots, on := wornNow(stats, now, func(i wornItem) bool { return i.Family == BootsOfSpeedID }); on {
		m.Quick = LiveWornPower(stats, boots.id, now) != nil
	}
	return m
}

// WornAttackSource is the item a label of WornMagic comes from, or "".
func WornAttackSource(label string) string {
	id := map[string]string{DisplacementDisadvantage: CloakOfDisplacementID, SpeedBootsDisadvantage: BootsOfSpeedID, ShimmerDisadvantage: robeDazzles}[label]
	if id == "" {
		return ""
	}
	return itemIdentityPrefix + id
}

// QuickSpeed is a Speed of feet, or 0 for the usual 30, in Boots of Speed.
func (m WornMagic) QuickSpeed(feet int) int {
	if feet = cmp.Or(feet, 30); m.Quick {
		return 2 * feet
	}
	return feet
}

const (
	ArrowCatchingShieldID = "arrow-catching-shield"
	GlovesOfSnaringID     = "gloves-of-missile-snaring"

	// arrowShieldArmor is what the shield adds to the Armor Class against ranged
	// attack rolls.
	arrowShieldArmor = 2
	// ArrowShieldFeet is how near the target of the attack has to be that the bearer
	// of the shield takes on itself.
	ArrowShieldFeet = 5

	// MissileWeapon and MissileOther are the AttackReceipt.Missile of a ranged attack
	// roll with a ranged or thrown weapon, and of any other.
	MissileWeapon = "weapon"
	MissileOther  = "other"
)

// MissileOf is the kind of missile a ranged attack roll of that name throws or shoots.
func MissileOf(name string) string {
	id := strings.ReplaceAll(strings.ToLower(name), " ", "-")
	if _, ok := LookupWeapon(id); !ok {
		return MissileOther
	}
	return MissileWeapon
}

// RangedArmor is what a worn shield adds to the Armor Class against ranged attack
// rolls. Its Value is 0 for none.
func (s *CharacterSheet) RangedArmor() Term {
	if s == nil {
		return Term{}
	}
	return s.arrowShield
}

// CatchesArrows is the item record of an Arrow-Catching Shield the character wields and
// is attuned to at campaign second now, or "".
func CatchesArrows(stats []byte, now int) string {
	id, _ := WornRing(stats, ArrowCatchingShieldID, now)
	return id
}

// CatchArrow turns a ranged attack roll on another creature to the bearer of an
// Arrow-Catching Shield with the given Armor Class. A 20 on the die hits anybody.
func CatchArrow(attack *AttackReceipt, bearer, name string, armorClass int) {
	attack.TargetID, attack.Target = bearer, name
	if attack.Die != 20 && attack.Total < armorClass {
		attack.Outcome, attack.Damage, attack.FoeExtra = "miss", 0, nil
	}
	attack.SourceIDs = append(attack.SourceIDs, itemIdentityPrefix+ArrowCatchingShieldID)
}

// CanSnare reports a hit that the character's Gloves of Missile Snaring can weaken: with
// a ranged or thrown weapon.
func CanSnare(stats []byte, attack *AttackReceipt, now int) bool {
	id, _ := WornRing(stats, GlovesOfSnaringID, now)
	return id != "" && attack != nil && attack.Missile == MissileWeapon && attack.Outcome != "miss" && attackDamage(attack) > 0
}

// SnareReceipt records what Gloves of Missile Snaring took from a hit.
type SnareReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	Die          int      `json:"die"`
	Dexterity    int      `json:"dexterity"`
	Reduction    int      `json:"reduction"`
	DamageBefore int      `json:"damage_before"`
	DamageAfter  int      `json:"damage_after"`
	SourceIDs    []string `json:"source_ids"`
}

// Snare lowers the waiting hit's damage by 1d10 plus the Dexterity modifier, before any
// Resistance.
func Snare(sheet *CharacterSheet, attack *AttackReceipt, dice Dice) (*SnareReceipt, error) {
	_, die, err := RollCohortDice(1, 10, dice)
	if err != nil {
		return nil, err
	}
	dexterity := sheet.Abilities["dexterity"].Modifier.Value
	r := &SnareReceipt{RulesVersion: "srd-5.2.1", Kind: GlovesOfSnaringID, Die: die, Dexterity: dexterity, Reduction: max(0, die+dexterity), SourceIDs: []string{itemIdentityPrefix + GlovesOfSnaringID}}
	r.DamageBefore, r.DamageAfter = lowerDamage(attack, r.Reduction)
	return r, nil
}

// lowerDamage takes less from a foe's whole hit, its further parts last, and returns the
// damage before and after.
func lowerDamage(attack *AttackReceipt, less int) (before, after int) {
	before = attackDamage(attack)
	take := func(damage *int) {
		cut := min(less, *damage)
		*damage, less = *damage-cut, less-cut
	}
	take(&attack.Damage)
	for i := range attack.FoeExtra {
		take(&attack.FoeExtra[i].Damage)
	}
	return before, attackDamage(attack)
}
