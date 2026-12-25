package srd521

import "strings"

// WindWallSource names the wall's barrier in an attack it turned aside.
const WindWallSource = "srd-5.2.1:content/spells/wind-wall"

// WindDeflects reports an ordinary projectile, which Wind Wall throws upward so
// that it misses: a weapon's piercing, bludgeoning or slashing missile. A
// boulder, hurled by a giant or a siege engine, passes; a spell's missile is not
// an ordinary projectile.
func WindDeflects(name, damageType string) bool {
	return WeaponDamage(damageType) && !strings.Contains(strings.ToLower(name), "boulder")
}

// WeaponDamage reports a damage type that weapons deal.
func WeaponDamage(damageType string) bool { return physicalDamage(strings.ToLower(damageType)) }
