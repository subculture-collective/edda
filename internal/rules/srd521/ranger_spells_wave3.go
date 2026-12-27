package srd521

import (
	"fmt"
	"slices"
)

// The third wave of Ranger spells of the isolated spell cohort (SRD 5.2.1 PDF
// pp. 128 and 162; adapted, see Attribution): Ensnaring Strike and Shillelagh.
// Both change a weapon attack: Ensnaring Strike follows a weapon hit, and
// Shillelagh changes what a club or quarterstaff attack rolls. Shillelagh is a
// Druid cantrip on the Ranger's list only with Druidic Warrior
// (RangerSpellAccess). Nothing here grants production casting.
//
// Ensnaring Strike is a level 1 Bonus Action cast with Verbal only, as the
// caster hits a creature with a weapon, with Concentration for up to 1 minute.
// The target makes a Strength saving throw, with Advantage if it is Large or
// larger. On a failure it has the Restrained condition until the spell ends; on
// a success the vines shrivel and the spell ends. While it is Restrained it
// takes 1d6 Piercing damage at the start of each of its turns, and 1d6 more
// for each slot level above 1. The target, or a creature within reach of it,
// can take an action to make a Strength (Athletics) check against the spell
// save DC; a success ends the spell.
//
// Shillelagh is a Bonus Action cast with Verbal, Somatic and a Material
// component (mistletoe), for 1 minute without Concentration. A Club or
// Quarterstaff the caster holds uses the caster's spellcasting ability, not
// Strength, for its melee attack and damage rolls, deals a d8 in place of its
// damage die (a d10 from character level 5, a d12 from 11, 2d6 from 17), and
// may deal Force damage instead of its normal type. Casting the spell again, or
// letting go of the weapon, ends it.
const (
	EnsnaringStrikeSpell = "ensnaring-strike"
	ShillelaghSpell      = "shillelagh"

	// EnsnaringSides is the die of the damage each Restrained turn; the dice
	// are one for each slot level.
	EnsnaringSides = 6
	// EnsnaringSeconds is the spell's longest span: 1 minute.
	EnsnaringSeconds = 60

	// ShillelaghKey saves the live effect on the weapon it changes, and
	// ShillelaghSeconds is how long it lasts.
	ShillelaghKey     = "srd521_shillelagh"
	ShillelaghSeconds = 60

	ensnaringInstancePrefix = "ensnaring-strike:"
)

// EnsnaringStrikeSource is the trusted source of Ensnaring Strike's Restrained
// instance.
const EnsnaringStrikeSource = prefix + "spells/ensnaring-strike"

// rangerWave3Spells are the third wave's spells. Ensnaring Strike has no
// Somatic component.
var rangerWave3Spells = []CohortSpell{
	{ID: EnsnaringStrikeSpell, Label: "Ensnaring Strike", Level: 1, Casting: CastingBonusAction, Concentration: EnsnaringSeconds},
	{ID: ShillelaghSpell, Label: "Shillelagh", Casting: CastingBonusAction, Somatic: true, MaterialText: "mistletoe"},
}

// EnsnaringTriggerKind reports a kind of hit Ensnaring Strike can follow: any
// weapon attack that hit, melee or ranged. An Unarmed Strike is not a weapon.
func EnsnaringTriggerKind(kind string) bool {
	return kind == StrikeMeleeWeapon || kind == StrikeRangedWeapon
}

// EnsnaringDice is the d6 count of each Restrained turn's damage: one, and one
// more for each slot level above 1.
func EnsnaringDice(slot int) int { return slot }

// EnsnaringInstanceID is the ID of one cast's Restrained instance.
func EnsnaringInstanceID(castID string) string { return ensnaringInstancePrefix + castID }

// EnsnaringAdvantage reports a size whose save has Advantage: Large or larger.
func EnsnaringAdvantage(size string) bool {
	return slices.Contains([]string{"large", "huge", "gargantuan"}, size)
}

// RollEnsnaring rolls Ensnaring Strike's Piercing dice for a slot of level 1
// to 9.
func RollEnsnaring(slot int, dice Dice) ([]int, int, error) {
	if slot < 1 || slot > 9 {
		return nil, 0, fmt.Errorf("Ensnaring Strike takes a slot of level 1 to 9")
	}
	return RollCohortDice(EnsnaringDice(slot), EnsnaringSides, dice)
}

// ShillelaghEffect is a live Shillelagh saved on the weapon it changes.
type ShillelaghEffect struct {
	CastID    string `json:"cast_id"`
	CasterID  string `json:"caster_id"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
}

// Live reports a Shillelagh whose span covers campaign second now.
func (e *ShillelaghEffect) Live(now int) bool {
	return e != nil && e.CastID != "" && e.CasterID != "" && e.StartedAt <= now && now < e.ExpiresAt && e.ExpiresAt-e.StartedAt == ShillelaghSeconds
}

// ShillelaghWeapon reports a weapon the spell can change: a Club or a
// Quarterstaff.
func ShillelaghWeapon(id string) bool { return id == "club" || id == "quarterstaff" }

// ShillelaghDie is the spell's damage die at character level: d8, d10 from 5,
// d12 from 11 and two d6 from 17.
func ShillelaghDie(level int) (dice, sides int) {
	switch {
	case level >= 17:
		return 2, 6
	case level >= 11:
		return 1, 12
	case level >= 5:
		return 1, 10
	}
	return 1, 8
}

// ShillelaghAttack changes w as the live spell does: its damage die, and Force
// damage when force is chosen. The caller has checked the weapon is a Club or a
// Quarterstaff the caster holds and the effect is live.
func ShillelaghAttack(w Weapon, level int, force bool) Weapon {
	w.Damage.Dice, w.Damage.Sides = ShillelaghDie(level)
	if force {
		w.Damage.Type = "force"
	}
	return w
}

// ShillelaghAbility is the ability the spell lets the attack use in place of
// Strength: the caster's spellcasting ability when its modifier is higher, or
// "" when Strength is as good.
func ShillelaghAbility(sheet *CharacterSheet) string {
	if sheet = sheet.Caster(ShillelaghSpell); sheet == nil || sheet.Spellcasting == nil || sheet.Spellcasting.Ability == "" {
		return ""
	}
	if sheet.Spellcasting.Modifier.Value > sheet.Abilities["strength"].Modifier.Value {
		return sheet.Spellcasting.Ability
	}
	return ""
}

// ShillelaghModifier is the attack modifier of w when a live Shillelagh has it
// roll ability, with the weapon's proficiency as usual.
func ShillelaghModifier(sheet *CharacterSheet, w Weapon, ability string) (Value, error) {
	return weaponModifierWith(sheet, w, ability)
}

// AbilityLabel is an ability's printed name, or "".
func AbilityLabel(ability string) string { return abilityLabels[ability] }
