package srd521

// Reverse Gravity (SRD 5.2.1 PDF p. 159; adapted, see Attribution) turns gravity
// around in a Cylinder: whoever nothing holds down falls up to its top, stays there,
// and falls back down when the spell ends.
const (
	// ReverseGravitySpell is a level 7 Action, range 100 feet, Concentration up to
	// 1 minute.
	ReverseGravitySpell = "reverse-gravity"
	// ReverseGravityHeight is how high the Cylinder is, in feet.
	ReverseGravityHeight = 100
	// EffectReverse is Reverse Gravity's fall (AreaSpell.Effect).
	EffectReverse = "reverse"

	reverseGravityRadius = 50
)

// gravitySpells are the spells of this file.
var gravitySpells = []CohortSpell{
	{ID: ReverseGravitySpell, Label: "Reverse Gravity", Level: 7, Casting: CastingAction, Concentration: 60, RangeFeet: 100, Somatic: true, MaterialText: "a lodestone and iron filings"},
}

func init() {
	areaSpells[ReverseGravitySpell] = AreaSpell{Shape: "cylinder", SizeFeet: reverseGravityRadius, Ability: "dexterity", Effect: EffectReverse}
	zoneRules[ReverseGravitySpell] = ZoneRule{Triggers: []string{ZoneEnters}}
}

// StaysPut reports a lasting area that its caster can walk away from: the casting
// range says nothing about it later.
func StaysPut(id string) bool {
	return WaitingArea(id) || id == MoonbeamSpell || id == ConjureCelestialSpell || id == ReverseGravitySpell || id == EarthquakeSpell || HasTurns(id)
}
