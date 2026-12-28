package srd521

import (
	"fmt"
	"slices"
)

// Martial Arts and Empowered Strikes (SRD 5.2.1 PDF pp. 50-51; adapted, see
// Attribution) on a Monk. The Martial Arts die is owned by the Monk
// class table and read from the Monk level, never the character level or a
// subclass.

const (
	FeatureMartialArts      = "martial-arts"
	FeatureEmpoweredStrikes = "empowered-strikes"

	martialArtsSource      = prefix + "monk/martial-arts"
	empoweredStrikesSource = prefix + "monk/empowered-strikes"
	forceDamageSource      = prefix + "damage-types/force"
)

// Unarmed Strike damage entries a Monk may choose. Each is "damage" with the
// Martial Arts die, the Force damage type, both, or neither.
const (
	UnarmedForce            = "damage-force"
	UnarmedMartialArts      = "martial-arts"
	UnarmedMartialArtsForce = "martial-arts-force"
)

// UnarmedDamageEntries lists the entries that make the damage attack.
var UnarmedDamageEntries = []string{UnarmedDamage, UnarmedRecklessDamage, UnarmedForce, UnarmedMartialArts, UnarmedMartialArtsForce}

// UnarmedDamageChoice splits a damage entry into whether it uses the Martial
// Arts die and Force. It reports false for any other entry.
func UnarmedDamageChoice(entry string) (martialArts, force, ok bool) {
	switch entry {
	case UnarmedDamage, UnarmedRecklessDamage:
		return false, false, true
	case UnarmedForce:
		return false, true, true
	case UnarmedMartialArts:
		return true, false, true
	case UnarmedMartialArtsForce:
		return true, true, true
	}
	return false, false, false
}

// MartialArtsDie is the sides of the Martial Arts die at a Monk level: d6
// from level 1, d8 from 5, d10 from 11 and d12 from 17. It is 0 outside
// levels 1 to 20.
func MartialArtsDie(monkLevel int) int {
	switch {
	case monkLevel < 1 || monkLevel > 20:
		return 0
	case monkLevel < 5:
		return 6
	case monkLevel < 11:
		return 8
	case monkLevel < 17:
		return 10
	}
	return 12
}

// MonkWeapon reports a Monk weapon: a Simple melee weapon, or a Martial melee
// weapon with the Light property.
func MonkWeapon(w ItemWeapon) bool {
	if w.AttackKind != "melee" {
		return false
	}
	return w.ProficiencyCategory == "simple" || w.ProficiencyCategory == "martial" && slices.Contains(w.Properties, "light")
}

// MartialArtsWeaponDie is the damage die of one attack with a weapon: the
// weapon's own, or the Martial Arts die when the Monk chooses it. The weapon
// must be a Monk weapon and the Monk must wear no armor and carry no Shield.
// Two hands on a Versatile weapon use its two-handed die as the normal one.
// The caller adds the one legal ability modifier; nothing here adds it twice.
func MartialArtsWeaponDie(monkLevel int, w ItemWeapon, twoHanded, noArmorOrShield, useMartialArts bool) (sides int, err error) {
	normal := w.Damage.Sides
	if twoHanded && w.VersatileDamage.Sides > 0 {
		normal = w.VersatileDamage.Sides
	}
	if !useMartialArts {
		return normal, nil
	}
	switch {
	case !MonkWeapon(w):
		return 0, fmt.Errorf("Martial Arts needs an unarmed strike or a Monk weapon")
	case !noArmorOrShield:
		return 0, fmt.Errorf("Martial Arts needs no armor and no Shield")
	case MartialArtsDie(monkLevel) == 0:
		return 0, fmt.Errorf("Martial Arts needs a Monk level from 1 to 20")
	}
	return MartialArtsDie(monkLevel), nil
}

// ResolveUnarmedStrike rolls the damage option's attack for one damage entry.
// Martial Arts replaces the 1 of the ordinary strike with its die and keeps
// the ability modifier once, so a Critical Hit doubles the die. Dexterity
// replaces Strength in both the attack and the damage. Force changes only the
// damage type. Brutal Strike's die is the caller's (ApplyBrutalStrike).
func ResolveUnarmedStrike(sheet *CharacterSheet, armorClass int, facts IncomingAttack, entry string, dice Dice) (*AttackReceipt, error) {
	c, ok := ParseUnarmedEntry(entry)
	martialArts, force := c.MartialArts, c.Force
	if !ok || c.Option != UnarmedDamage || ((martialArts || c.Dexterity || c.Bonus) && !HasFeature(sheet, FeatureMartialArts)) || (force && !HasFeature(sheet, FeatureEmpoweredStrikes)) || (c.Brutal != "" && !HasFeature(sheet, FeatureBrutalStrike)) {
		return nil, fmt.Errorf("unsupported Unarmed Strike damage choice")
	}
	if sheet == nil || sheet.RulesVersion != "srd-5.2.1" || armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("supported sheet, target and dice required")
	}
	ability := sheet.Abilities[c.Ability()].Modifier.Value
	damageType, sides, modifier := "bludgeoning", 0, 1+ability
	if martialArts {
		sides, modifier = MartialArtsDie(sheet.MonkLevel), ability
	}
	if force {
		damageType = "force"
	}
	armor := sheet.HinderAttack(&facts, c.Ability())
	facts.championCriticalMinimum, facts.lucky = ChampionCriticalMinimum(sheet), HasLuck(sheet)
	r, err := resolveAttackRoll(sheet.RulesVersion, "Unarmed Strike", withExhaustion(sheet, UnarmedModifier(sheet, c.Ability())), modifier, sides, damageType, armorClass, facts, dice)
	if err != nil {
		return nil, err
	}
	sources := append([]string{prefix + "d20-tests/attack-rolls", UnarmedSource}, armor...)
	if sides > 0 {
		sources = append(sources, prefix+"damage/critical-hits")
	}
	if martialArts || c.Dexterity || c.Bonus {
		sources = append(sources, martialArtsSource)
	}
	if force {
		sources = append(sources, empoweredStrikesSource, forceDamageSource)
	}
	for _, id := range r.SourceIDs {
		if id != prefix+"weapons/longsword" && !slices.Contains(sources, id) {
			sources = append(sources, id)
		}
	}
	r.SourceIDs = sources
	return r, nil
}

// SelfRestorationConditions are the conditions the Monk's Self-Restoration may
// remove from the Monk at the end of each of the Monk's turns.
var SelfRestorationConditions = []string{ConditionCharmed, ConditionFrightened, ConditionPoisoned}

// ResolveSelfRestoration ends the one named condition on the Monk. It ends
// every instance of that condition, as any removal of a condition does, and
// leaves the other conditions. The caller checks it is the end of the Monk's
// own turn; this never touches another creature.
func ResolveSelfRestoration(sheet *CharacterSheet, before Conditions, condition string) (*ConditionEndReceipt, error) {
	if !HasFeature(sheet, FeatureSelfRestoration) || !slices.Contains(SelfRestorationConditions, condition) || !before.Has(condition) {
		return nil, fmt.Errorf("Self-Restoration needs a Monk of level 10 holding Charmed, Frightened or Poisoned")
	}
	return ResolveConditionEnd(before, ConditionEndEvent{Source: selfRestorationSource, Conditions: []string{condition}})
}

// ForgoingFoodAndDrinkCausesExhaustion reports whether going without food and
// drink gives the character Exhaustion. A Monk with Self-Restoration is exempt, and so
// is whoever needs neither. The exemption neither removes Exhaustion the character has
// nor stops any other cause of it.
func ForgoingFoodAndDrinkCausesExhaustion(sheet *CharacterSheet) bool {
	return Sustenance(sheet) == ""
}

// Sustenance names what spares the character the Exhaustion of going without food and
// drink, or "".
func Sustenance(sheet *CharacterSheet) string {
	if Nourished(sheet) {
		return sheet.nourished
	}
	if HasFeature(sheet, FeatureSelfRestoration) {
		return "Self-Restoration"
	}
	return ""
}

// Nourished reports a character that needs no food or drink at all, so a day without
// them is no day of hunger.
func Nourished(sheet *CharacterSheet) bool { return sheet != nil && sheet.nourished != "" }
