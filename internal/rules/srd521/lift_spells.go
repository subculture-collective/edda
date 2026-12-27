package srd521

import (
	"slices"
	"strings"
)

// The lift spells hold one creature or object by magic: Telekinesis and Levitate (SRD
// 5.2.1 PDF pp. 167-168 and 144-145; adapted, see Attribution). In a fight Edda moves
// the creature itself. What happens to an object, or to a creature outside a fight, the
// player says and the storyteller rules.
const (
	TelekinesisSpell      = "telekinesis"
	TelekinesisRangeFeet  = 60
	TelekinesisMoveFeet   = 30
	TelekinesisSecondsMax = 600

	// What Telekinesis does to a creature of a fight, and GripStory anything else.
	GripLift  = "grip-lift"
	GripPush  = "grip-push"
	GripPull  = "grip-pull"
	GripWrest = "grip-wrest"
	GripStory = "grip-story"

	// The ways to cast Levitate: on yourself, on a creature of a fight, or on anything
	// else.
	FloatSelf     = "float-self"
	FloatCreature = "float-creature"
	FloatStory    = "float-story"
	// FloatRise takes the caster up or down as part of their move, and FloatShift the
	// creature they lifted, as a Magic action.
	FloatRise  = "float-rise"
	FloatShift = "float-shift"

	// liftAgain starts a later use that does the same as a way to cast.
	liftAgain = "again-"
)

var liftSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: TelekinesisSpell, Label: "Telekinesis", Level: 5, Casting: CastingAction, Concentration: TelekinesisSecondsMax, RangeFeet: TelekinesisRangeFeet, Somatic: true}, Lift: true,
		Asks: "What you move by thought, and where it goes or what you do with it"},
	{CohortSpell: CohortSpell{ID: LevitateSpell, Label: "Levitate", Level: 2, Casting: CastingAction, Concentration: LevitateSecondsMax, RangeFeet: LevitateRangeFeet, Somatic: true, MaterialText: "a metal spring"}, Lift: true,
		Asks: "What you lift, or move up or down"},
}

var liftWays = map[string][]SpellChoice{
	TelekinesisSpell: {
		{ID: GripLift, Label: "Lift a creature into the air"},
		{ID: GripPush, Label: "Move a creature away from you"},
		{ID: GripPull, Label: "Move a creature toward you"},
		{ID: GripWrest, Label: "Pull a creature's weapon out of its hands"},
		{ID: GripStory, Label: "Move an object, or a creature outside a fight"},
	},
	LevitateSpell: {
		{ID: FloatSelf, Label: "Rise into the air yourself"},
		{ID: FloatCreature, Label: "Lift a creature in a fight"},
		{ID: FloatStory, Label: "Lift an object, or a creature outside a fight"},
	},
}

func liftChoices(id string) []SpellChoice { return slices.Clone(liftWays[id]) }

// LiftChoice reads a choice of a lift spell: what it does, and whether a later turn asks
// for it.
func LiftChoice(choice string) (does string, later, ok bool) {
	switch choice {
	case FloatRise, FloatShift:
		return choice, true, true
	case CohortAscendantStep:
		return FloatSelf, false, true
	}
	does, later = strings.CutPrefix(choice, liftAgain)
	if later && (does == FloatSelf || does == FloatCreature) {
		return "", false, false
	}
	for _, ways := range liftWays {
		if slices.ContainsFunc(ways, func(c SpellChoice) bool { return c.ID == does }) {
			return does, later, true
		}
	}
	return "", false, false
}

// liftLater reports a later use of a live lift spell.
func liftLater(choice string) bool {
	_, later, ok := LiftChoice(choice)
	return ok && later
}

// LiftFights reports a use of a lift spell that Edda plays in a fight only.
func LiftFights(choice string) bool {
	does, _, ok := LiftChoice(choice)
	return ok && does != FloatSelf && does != FloatRise && !liftTells(does)
}

// LiftTells reports a use of a lift spell that the storyteller rules on.
func LiftTells(choice string) bool {
	does, _, ok := LiftChoice(choice)
	return ok && liftTells(does)
}

func liftTells(does string) bool { return does == GripStory || does == FloatStory }

// LiftRaises reports a use of a lift spell that takes somebody higher or lower, which
// needs the space above them.
func LiftRaises(choice string) bool {
	does, _, ok := LiftChoice(choice)
	return ok && (does == GripLift || does == FloatSelf || does == FloatCreature || does == FloatRise || does == FloatShift)
}

// liftUses are the later uses of a live lift spell.
func liftUses(id string) []SpellChoice {
	if id == LevitateSpell {
		return []SpellChoice{
			{ID: FloatRise, Label: "Go up or down (part of your move)", Slotless: true},
			{ID: FloatShift, Label: "Move the creature you lifted up or down (Magic action)", Slotless: true},
			{ID: liftAgain + FloatStory, Label: "Move what you lifted up or down (Magic action)", Slotless: true},
		}
	}
	out := liftChoices(id)
	for i, c := range out {
		out[i] = SpellChoice{ID: liftAgain + c.ID, Label: c.Label + " (Magic action)", Slotless: true}
	}
	return out
}

// liftCheck is the question that decides what a lift spell can do to an object, or to a
// creature outside a fight.
func liftCheck(id, choice string) string {
	_, later, _ := LiftChoice(choice)
	switch {
	case id == TelekinesisSpell:
		return "Can you see it within 60 feet, is it Huge or smaller, and does it move no more than 30 feet and stay within that range? You can handle an object this way, but do no more than a simple tool needs."
	case later:
		return "Is it still within 60 feet, and does it go up or down no more than 20 feet?"
	}
	return "Can you see it within 60 feet, and does it rise no more than 20 feet? An object must be loose and weigh no more than 500 pounds."
}

// liftEffect is what a lift spell does.
func liftEffect(id string) string {
	if id == LevitateSpell {
		return "One creature or loose object that the caster sees within 60 feet rises up to 20 feet and stays in the air. An object can weigh up to 500 pounds, and an unwilling creature is unaffected if it succeeds on a Constitution saving throw. The target moves only by pushing or pulling against something fixed in its reach, as if it climbed. On their turn the caster takes it up or down by up to 20 feet: themselves as part of their move, anything else with a Magic action and within 60 feet. When the spell ends, it floats gently to the ground."
	}
	return "The caster moves creatures or objects by thought. Now, and with a Magic action on each later turn, they take hold of one that they see within 60 feet and that is Huge or smaller. A creature that fails a Strength saving throw moves up to 30 feet in any direction within that range and is Restrained until the end of the caster's next turn. If it was lifted into the air, it hangs there until then, and falls unless it fails the save again. An object moves up to 30 feet. A creature that wears or carries it keeps it with a successful Strength saving throw. The caster can also handle a simple tool this way. When they take hold of something else, the spell lets go of what it held."
}

// LiftSave is the saving throw against a lift spell.
func LiftSave(id string) string {
	if id == LevitateSpell {
		return "constitution"
	}
	return "strength"
}

// TelekinesisTooBig reports a creature of size that Telekinesis can't move.
func TelekinesisTooBig(size string) bool { return size == "gargantuan" }

// TelekinesisLift is how high a creature hangs that is height feet up and that
// Telekinesis lifts: 30 feet higher, within 60 feet of the caster, and no higher than the
// space above it.
func TelekinesisLift(height, caster, headroom int) int {
	return max(height, min(height+TelekinesisMoveFeet, caster+TelekinesisRangeFeet, headroom))
}

// TelekinesisPush is how far a creature ground feet away moves when Telekinesis takes it
// away from the caster: 30 feet, within 60 feet of them.
func TelekinesisPush(ground int) int {
	return max(0, min(TelekinesisMoveFeet, TelekinesisRangeFeet-ground))
}

// TelekinesisHold is the Restrained condition of a creature that the cast holds.
func TelekinesisHold(cast, creature string) ConditionInstance {
	return ConditionInstance{ID: TelekinesisSpell + ":" + cast + ":" + creature, Condition: ConditionRestrained, Source: SourceID(TelekinesisSpell)}
}
