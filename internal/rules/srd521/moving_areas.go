package srd521

// Some lasting areas go where their caster sends them: a Flaming Sphere rolls along the
// ground, a Moonbeam's Cylinder of light moves, a Gust of Wind turns, and a pillar of light
// or a spectral pack goes along with its caster (SRD 5.2.1 PDF pp. 117, 118, 132, 138 and
// 150; adapted, see Attribution).
const (
	// FlamingSphereSpell is a level 2 Action, range 60 feet, Concentration up to 1
	// minute. A creature that ends its turn within FlamingSphereReach feet of the sphere
	// saves against its fire.
	FlamingSphereSpell = "flaming-sphere"
	FlamingSphereReach = 5
	// FlamingSphereBright is how far the sphere sheds Bright Light. It sheds Dim Light as
	// far again.
	FlamingSphereBright = 20

	// SphereRoll is the Bonus Action that rolls a live Flaming Sphere, and BeamMove the
	// Magic action that moves a live Moonbeam.
	SphereRoll = "sphere-roll"
	BeamMove   = "move-beam"

	// MoonbeamTrueForm tells what a failed save against Moonbeam does to a creature that
	// has shape-shifted, and MoonbeamHolds why it can't do so again.
	MoonbeamTrueForm = "; it reverts to its true form and can't shape-shift until it leaves the beam"
	MoonbeamHolds    = "The Moonbeam keeps you in your true form until you leave it."
)

// movingSpells are the spells of this file. The others that move are with their waves.
var movingSpells = []CohortSpell{
	{ID: FlamingSphereSpell, Label: "Flaming Sphere", Level: 2, Casting: CastingAction, RangeFeet: 60, Concentration: 60, Somatic: true, MaterialText: "a ball of wax"},
}

// AreaMove is how the caster of a lasting area moves it.
type AreaMove struct {
	Choice, Label string
	// Does says it in a receipt, and Casting is the action that it takes. One without an
	// action goes along when its caster moves, once a turn.
	Does, Casting string
	// Rams marks an area that stops at the first creature whose space it enters. That
	// creature saves at once, apart from the save at the end of its own turn.
	Rams bool
	// Catches marks an area in which each creature that it moves onto saves at once.
	Catches bool
	// Later marks an area that can't move on the turn of its cast.
	Later bool
}

var areaMoves = map[string]AreaMove{
	FlamingSphereSpell: {Choice: SphereRoll, Label: "Roll the sphere up to 30 feet (Bonus Action)", Does: "roll the sphere", Casting: CastingBonusAction, Rams: true},
	GustOfWindSpell:    {Choice: GustTurn, Label: "Turn the wind in another direction (Bonus Action)", Does: "turn the wind", Casting: CastingBonusAction, Later: true},
	MoonbeamSpell:      {Choice: BeamMove, Label: "Move the beam up to 60 feet (Magic action)", Does: "move the beam", Casting: CastingAction, Catches: true, Later: true},
}

// AreaMoveOf is how the live area of a spell moves.
func AreaMoveOf(spell string) (AreaMove, bool) {
	m, ok := areaMoves[spell]
	return m, ok
}

// CostName is the action that the move takes.
func (m AreaMove) CostName() string {
	switch m.Casting {
	case CastingBonusAction:
		return "Bonus Action"
	case "":
		return "no action"
	}
	return "Magic action"
}

// MovesArea reports a later use of a live spell that moves its area.
func MovesArea(choice string) bool {
	return choice == SphereRoll || choice == GustTurn || choice == BeamMove || choice == PillarMove || choice == PackMove
}

// moveChoices are the later use of a live area that moves.
func moveChoices(id string) []SpellChoice {
	m, ok := areaMoves[id]
	if !ok {
		return nil
	}
	return []SpellChoice{{ID: m.Choice, Label: m.Label, Slotless: true}}
}

func init() {
	areaSpells[FlamingSphereSpell] = AreaSpell{Shape: "sphere", SizeFeet: FlamingSphereReach, Ability: "dexterity", Damage: []DamageDice{{"fire", 2, 6}}, HalfOnSave: true, Ignites: true, Waits: true}
	zoneRules[FlamingSphereSpell] = ZoneRule{Triggers: []string{ZoneTurnEnd}, Damage: true}
}
