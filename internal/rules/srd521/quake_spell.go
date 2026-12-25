package srd521

// Earthquake (SRD 5.2.1 PDF p. 127; adapted, see Attribution) shakes a wide circle of
// ground for as long as its caster concentrates: whoever stands on it may fall, fissures
// open in it, and buildings come down.
const (
	// EarthquakeSpell is a level 8 Action, range 500 feet, Concentration up to 1 minute.
	EarthquakeSpell = "earthquake"
	// EffectQuake is Earthquake's tremor (AreaSpell.Effect).
	EffectQuake = "quake"
	// QuakeStructureDamage is the Bludgeoning damage that each tremor deals to a structure
	// that touches the ground there.
	QuakeStructureDamage = 50
	// QuakeCollapseDice is how many d6 a collapsing structure deals.
	QuakeCollapseDice = 12
	// RubbleDC is the Strength (Athletics) check that frees whoever is buried.
	RubbleDC = 20
	// RubbleSource is the source of the Restrained condition of whoever is buried in
	// rubble. The rubble itself isn't magical.
	RubbleSource = prefix + "rules-glossary/restrained"

	quakeRadius = 100
)

// quakeSpells are the spells of this file.
var quakeSpells = []CohortSpell{
	{ID: EarthquakeSpell, Label: "Earthquake", Level: 8, Casting: CastingAction, Concentration: 60, RangeFeet: 500, Somatic: true, MaterialText: "a fractured rock"},
}

func init() {
	areaSpells[EarthquakeSpell] = AreaSpell{Shape: "circle", SizeFeet: quakeRadius, Ability: "dexterity", Effect: EffectQuake}
	// The tremors come at the end of the caster's turns, whoever else's turns end there.
	zoneRules[EarthquakeSpell] = ZoneRule{Difficult: true}
}

// RollFissures rolls how many fissures open.
func RollFissures(dice Dice) (int, error) {
	_, n, err := RollCohortDice(1, 6, dice)
	return n, err
}

// RollFissureDepth rolls how deep one fissure is, in feet.
func RollFissureDepth(dice Dice) (int, error) {
	_, n, err := RollCohortDice(1, 10, dice)
	return n * 10, err
}

// RubbleReach is how far from a collapsing structure of this height a creature is still
// hit, in feet.
func RubbleReach(height int) int { return height / 2 }

// QuakeTremors is how many tremors bring a structure with this many Hit Points down.
func QuakeTremors(hp int) int { return (hp + QuakeStructureDamage - 1) / QuakeStructureDamage }

// Rubble is the condition of a creature that a structure buried when it collapsed under
// the Earthquake of cast.
func Rubble(cast string) ConditionInstance {
	return ConditionInstance{ID: EscapableInstancePrefix(RubbleSource) + cast, Condition: ConditionRestrained, Source: RubbleSource}
}
