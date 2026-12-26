package srd521

import "slices"

// Two conjured spirits that aren't creatures of the fight (SRD 5.2.1 PDF p. 118; adapted,
// see Attribution): a pillar of light from the Upper Planes, and a spirit from the Feywild
// that strikes from beside its target, as a Spiritual Weapon does.
const (
	// ConjureCelestialSpell is a level 7 Action, range 90 feet, Concentration up to 10
	// minutes. PillarMove moves the live Cylinder up to 30 feet when its caster moves.
	ConjureCelestialSpell = "conjure-celestial"
	PillarMove            = "move-pillar"

	// ConjureFeySpell is a level 6 Action, range 60 feet, Concentration up to 10 minutes.
	// On later turns a Bonus Action teleports the spirit up to ConjureFeyMove feet and
	// attacks again. ConjureFeySource is the source of the fear that its hit gives.
	ConjureFeySpell  = "conjure-fey"
	ConjureFeyMove   = 30
	ConjureFeySource = prefix + "spells/conjure-fey"
)

// conjuredSpirits are the spells of this file.
var conjuredSpirits = []CohortSpell{
	{ID: ConjureCelestialSpell, Label: "Conjure Celestial", Level: 7, Casting: CastingAction, Concentration: 600, RangeFeet: 90, Somatic: true},
	{ID: ConjureFeySpell, Label: "Conjure Fey", Level: 6, Casting: CastingAction, Concentration: 600, RangeFeet: 60, Somatic: true},
}

func init() {
	areaSpells[ConjureCelestialSpell] = AreaSpell{Shape: "cylinder", SizeFeet: 10, Ability: "dexterity", Damage: []DamageDice{{"radiant", 6, 12}}, HalfOnSave: true}
	zoneRules[ConjureCelestialSpell] = ZoneRule{Triggers: []string{ZoneEnters, ZoneTurnEnd}, Damage: true}
	areaMoves[ConjureCelestialSpell] = AreaMove{Choice: PillarMove, Label: "Move the pillar up to 30 feet after you move (no action)", Does: "move the pillar", Catches: true}
	attackSpells[ConjureFeySpell] = AttackSpell{Sides: 12, Type: "psychic", Dice: 3, AddModifier: true}
}

// HealingLight rolls what Conjure Celestial's Healing Light restores: 4d12, plus 1d12 for
// each slot level above 7, plus the casting modifier.
func HealingLight(slot, modifier int, dice Dice) ([]int, int, error) {
	rolls, total, err := RollCohortDice(4+max(0, slot-7), 12, dice)
	return rolls, max(0, total+modifier), err
}

// ConjuredStriker is something conjured that isn't a creature and strikes from beside its
// target: a Spiritual Weapon, an Arcane Sword or the spirit of Conjure Fey.
type ConjuredStriker struct {
	// Name is what the texts call it, Moves how it goes elsewhere, and Feet how far.
	Name, Moves string
	Feet        int
}

// StrikerOf is what a spell conjures to strike for its caster.
func StrikerOf(spell string) (ConjuredStriker, bool) {
	switch spell {
	case SpiritualWeaponSpell:
		return ConjuredStriker{"weapon", "moves", SpiritualWeaponMove}, true
	case ConjureFeySpell:
		return ConjuredStriker{"spirit", "teleports", ConjureFeyMove}, true
	case ArcaneSwordSpell:
		return ConjuredStriker{"sword", "moves", ArcaneSwordMove}, true
	}
	return ConjuredStriker{}, false
}

// spiritChoices are the later uses of this file's spells. The pillar's is in moveChoices.
func spiritChoices(id string) []SpellChoice {
	if id != ConjureFeySpell {
		return nil
	}
	return []SpellChoice{{ID: CohortRepeat, Label: "Teleport the spirit up to 30 feet and attack again (Bonus Action; no slot)", Slotless: true}}
}

// strikesAgain reports a spell whose caster attacks with it again as a Bonus Action.
func strikesAgain(id string) bool {
	return slices.Contains([]string{SpiritualWeaponSpell, ConjureFeySpell, ArcaneSwordSpell, HeatMetalSpell}, id)
}

// UsedLater reports a spell cast with an action whose Bonus Action comes only on later
// turns.
func UsedLater(id string) bool {
	return id == ConjureFeySpell || id == ArcaneSwordSpell || id == HeatMetalSpell
}
