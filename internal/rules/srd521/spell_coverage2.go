package srd521

import "slices"

// The second spell-coverage wave (SRD 5.2.1 PDF pp. 131, 135-136, 141, 143-144,
// 160, 163 and 166-171; adapted, see Attribution): spells the shared Advantage
// rider, the foe roll modifiers, light and sight, and summons made reachable.
// They are cohort spells: a caster whose printed list names one casts it through
// the spell cohort path. Nothing here grants production casting.
const (
	GuidingBoltSpell = "guiding-bolt"
	FaerieFireSpell  = "faerie-fire"
	HarmSpell        = "harm"

	// HarmSource is the trusted source of the Hit Point maximum reduction a
	// failed Harm save leaves.
	HarmSource = prefix + "spells/harm"

	// GuidingBoltAdvantage and FaerieFireAdvantage label the Advantage the
	// riders give an attack roll against their target.
	GuidingBoltAdvantage = "Guiding Bolt: the target glows, so the next attack roll made against it has Advantage"
	FaerieFireAdvantage  = "Faerie Fire: the target is outlined in light, so attack rolls against it have Advantage"

	// GuidingBoltDice is the d6 count of Guiding Bolt's hit before higher slots.
	GuidingBoltDice = 4
	// FaerieFireColors are the outline colors the caster chooses from.
	FaerieFireColors = "blue, green or violet"
)

// coverage2AttackSpells are the second wave's spell attacks.
var coverage2AttackSpells = []CohortSpell{
	{ID: GuidingBoltSpell, Label: "Guiding Bolt", Level: 1, Casting: CastingAction, RangeFeet: 120, Somatic: true},
}

// coverage2AreaSpells are the second wave's area spells.
var coverage2AreaSpells = []CohortSpell{
	{ID: FaerieFireSpell, Label: "Faerie Fire", Level: 1, Casting: CastingAction, Concentration: 60, RangeFeet: 60},
	// Harm saves one visible creature like Finger of Death does.
	{ID: HarmSpell, Label: "Harm", Level: 6, Casting: CastingAction, RangeFeet: 60, Somatic: true},
}

func init() {
	// Guiding Bolt: a ranged spell attack for 4d6 Radiant damage, one more d6
	// for each slot level above 1.
	attackSpells[GuidingBoltSpell] = AttackSpell{Sides: 6, Type: "radiant", Ranged: true, Dice: GuidingBoltDice}
	// Faerie Fire: a 20-foot Cube; each creature in it saves or is outlined.
	areaSpells[FaerieFireSpell] = AreaSpell{Shape: "cube", SizeFeet: 20, Ability: "dexterity", Exposed: true}
	// Harm: 14d6 Necrotic on a failed Constitution save, half on a success; a
	// higher slot adds nothing. A failure also lowers the creature's Hit Point
	// maximum by the damage it took.
	areaSpells[HarmSpell] = AreaSpell{Shape: "creature", Ability: "constitution", Damage: []DamageDice{{"necrotic", 14, 6}}, HalfOnSave: true, Fixed: true}
}

// coverage2Spells lists every spell of this wave.
func coverage2Spells() []CohortSpell {
	return slices.Concat(coverage2AttackSpells, coverage2AreaSpells)
}
