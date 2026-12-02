package srd521

// Vicious Mockery (SRD 5.2.1 PDF p. 171; adapted, see Attribution): a Bard and
// Warlock cantrip. One creature the caster can see within 60 feet makes a
// Wisdom saving throw or takes 1d6 Psychic damage (one more die at total
// levels 5, 11 and 17) and has Disadvantage on the next attack roll it makes
// before the end of its next turn. The spell has a Verbal component only. A
// creature the caster can hear but not see is not offered: Edda records
// no hearing, and the caster's sight is the only perception the spell reads.
const (
	ViciousMockerySpell = "vicious-mockery"
	// ViciousMockeryDisadvantage labels the Disadvantage on the creature's
	// next attack roll.
	ViciousMockeryDisadvantage = "Vicious Mockery"
	ViciousMockerySource       = prefix + "spells/vicious-mockery"
)

// bardAreaSpells are the Bard spells the area and save path resolves, as it
// does the Warlock's.
var bardAreaSpells = []CohortSpell{
	{ID: ViciousMockerySpell, Label: "Vicious Mockery", Casting: CastingAction, RangeFeet: 60},
}

func init() {
	areaSpells[ViciousMockerySpell] = AreaSpell{Shape: "creature", Ability: "wisdom", Damage: []DamageDice{{"psychic", 1, 6}}}
}
