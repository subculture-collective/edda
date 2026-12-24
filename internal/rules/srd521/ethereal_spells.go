package srd521

import "slices"

// Ethereal spells take the caster out of the world around them, onto the Border
// Ethereal or out of time (SRD 5.2.1 pp. 113, 131 and 170; adapted, see
// Attribution). They are story spells whose effect Edda enforces too: whoever is
// on the Ethereal Plane touches nobody here, and nobody here touches them.
const (
	EtherealnessSpell = "etherealness"
	BlinkSpell        = "blink"
	TimeStopSpell     = "time-stop"

	// EtherealPlane is the plane Etherealness and Blink border on.
	EtherealPlane = "Ethereal Plane"

	// BlinkFeet is how far from the space they left a blinking caster can come
	// back, and blinkAway the lowest d6 that takes them away.
	BlinkFeet = 10
	blinkAway = 4
	// etherealCompanyFeet is how near Etherealness's company has to be.
	etherealCompanyFeet = 10
)

// StoryBlinkBack comes back from a Blink in another space than the one the caster
// left.
const StoryBlinkBack = "blink-back"

var etherealSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: BlinkSpell, Label: "Blink", Level: 3, Casting: CastingAction, Somatic: true}, Seconds: 60, Once: true,
		Effect: "At the end of each of the caster's turns the caster rolls a d6. On a 4 or higher they vanish onto the Ethereal Plane until the start of their next turn. There they see this plane in gray, up to 60 feet away, and nobody here can perceive, harm or help them without special means. They come back to a free space they choose and can see, within 10 feet of the one they left."},
	{CohortSpell: CohortSpell{ID: EtherealnessSpell, Label: "Etherealness", Level: 7, Casting: CastingAction, Somatic: true}, Seconds: 8 * storyHour, Once: true,
		Effect: "The caster steps into the Border Ethereal, where the Ethereal Plane overlaps the plane they were on. They can move in any direction, and up or down at half the pace. They see the plane they left in gray, up to 60 feet away. They can affect only what is on the Ethereal Plane, and only that can affect them. Nobody here perceives them without special means. When the spell ends they are back in the spot they had reached. If something fills it, they are put into the nearest free space and take 2 Force damage for each foot of the way."},
	{CohortSpell: CohortSpell{ID: TimeStopSpell, Label: "Time Stop", Level: 9, Casting: CastingAction},
		Effect: "Time stops for everyone but the caster, who takes 1d4 + 1 turns in a row. The spell ends when something the caster does in those turns, or an effect they make in them, affects another creature or an object somebody else wears or carries. It also ends when the caster is more than 1,000 feet from where they cast it."},
}

// unborderingPlanes don't border the Ethereal Plane: the Outer Planes, the
// Astral Plane, and the Ethereal Plane itself.
var unborderingPlanes = []string{
	EtherealPlane, "Border Ethereal", "Astral Plane", "Astral Sea", "Outer Planes",
	"Arborea", "Arcadia", "Beastlands", "Bytopia", "Elysium", "Mechanus", "Mount Celestia", "Ysgard",
	"Abyss", "Acheron", "Carceri", "Gehenna", "Hades", "Limbo", "Nine Hells", "Pandemonium", "Outlands",
}

// BordersEthereal reports a plane from which Etherealness and Blink reach the
// Ethereal Plane. A plane the rules don't name is taken to border it.
func BordersEthereal(plane string) bool {
	return !slices.ContainsFunc(unborderingPlanes, func(p string) bool { return SamePlane(p, plane) })
}

// GoesEthereal reports a spell that takes its caster to the Ethereal Plane.
func GoesEthereal(spell string) bool { return spell == EtherealnessSpell || spell == BlinkSpell }

// etherealTrip is who steps onto the Border Ethereal with a caster of
// Etherealness: up to three creatures, the caster among them, for each slot
// level above 7.
func etherealTrip(slot int) Trip {
	company := 3*(slot-7) - 1
	if company <= 0 {
		return Trip{Stay: true, Alone: true}
	}
	return Trip{Stay: true, Company: company, Feet: etherealCompanyFeet}
}

// RollBlink rolls the d6 at the end of a blinking caster's turn, and says
// whether it takes them to the Ethereal Plane.
func RollBlink(dice Dice) (d6 int, away bool, err error) {
	_, d6, err = RollCohortDice(1, 6, dice)
	return d6, d6 >= blinkAway, err
}

// RollTimeStop rolls how many turns in a row Time Stop gives.
func RollTimeStop(dice Dice) (int, error) {
	_, d4, err := RollCohortDice(1, 4, dice)
	return d4 + 1, err
}

// ShuntDamage is the Force damage of being put feet away from an occupied space
// when Etherealness ends.
func ShuntDamage(feet int) int { return 2 * feet }
