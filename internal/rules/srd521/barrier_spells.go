package srd521

import (
	"fmt"
	"slices"
)

// The barrier spells stop some creatures or some spells and let everything else
// through: Magic Circle, Antilife Shell, Globe of Invulnerability and Antimagic Field
// (SRD 5.2.1 PDF pp. 109, 136 and 145; adapted, see Attribution). Who is inside one is the
// caster's to say, or follows from the distances in a fight.
const (
	MagicCircleSpell    = "magic-circle"
	AntilifeShellSpell  = "antilife-shell"
	GlobeSpell          = "globe-of-invulnerability"
	AntimagicFieldSpell = "antimagic-field"

	// BarrierFeet is how far each of them reaches from its middle.
	BarrierFeet = 10

	SilverPowderID     = "powdered-silver"
	SilverPowderMinGP  = 100
	CircleKeepsOut     = "keep-out"
	CircleKeepsIn      = "keep-in"
	circleHoursPerSlot = 1

	// MagicCircleDisadvantage labels what the circle does to the attack rolls of a
	// creature it affects.
	MagicCircleDisadvantage = "Magic Circle protects the target from the attacker"
)

var barrierSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: MagicCircleSpell, Label: "Magic Circle", Level: 3, Casting: CastingMinute, RangeFeet: 10, Somatic: true, MaterialText: "salt and powdered silver worth 100+ GP, consumed", Costly: true}, Seconds: storyHour, Barrier: true,
		Asks: "Where on the ground the middle of the circle is", Check: "Is that point on the ground, in sight and within 10 feet, and are the creatures named, and nobody else, within 10 feet of it?"},
	{CohortSpell: CohortSpell{ID: AntilifeShellSpell, Label: "Antilife Shell", Level: 5, Casting: CastingAction, Concentration: storyHour, Somatic: true}, Barrier: true,
		Effect: "An aura reaches 10 feet from the caster and moves with them. No creature can pass or reach through it, in or out, except Constructs and Undead. A creature that it stops can still cast spells and make attacks with ranged or Reach weapons through it. If the caster moves so that a creature it stops is forced through it, the spell ends."},
	{CohortSpell: CohortSpell{ID: GlobeSpell, Label: "Globe of Invulnerability", Level: 6, Casting: CastingAction, Concentration: 60, Somatic: true, MaterialText: "a glass bead"}, Barrier: true},
	{CohortSpell: CohortSpell{ID: AntimagicFieldSpell, Label: "Antimagic Field", Level: 8, Casting: CastingAction, Concentration: storyHour, Somatic: true, MaterialText: "iron filings"}, Barrier: true,
		Effect: "An aura of antimagic reaches 10 feet from the caster and moves with them. Nobody inside it can cast spells, take Magic actions or create other magical effects, and nothing of that kind that comes from outside reaches anybody inside. Magic items don't work there, and ongoing spells do nothing, though their time runs on. No area of a spell extends into the aura, nobody can teleport or travel between planes to or from it, and a portal inside it is closed for as long. Spells cast by an Artifact or a deity aren't suppressed, and Dispel Magic does nothing to the aura."},
}

// BarrierFollows reports a barrier that moves with its caster.
func BarrierFollows(spell string) bool {
	return spell == AntilifeShellSpell || spell == AntimagicFieldSpell
}

// barrierChoices are the ways to cast a barrier.
func barrierChoices(id string) []SpellChoice {
	if id != MagicCircleSpell {
		return nil
	}
	return []SpellChoice{{ID: CircleKeepsOut, Label: "Keep creatures out, and protect who is inside"}, {ID: CircleKeepsIn, Label: "Keep creatures in, and protect who is outside"}}
}

// IsBarrierSpell reports a barrier.
func IsBarrierSpell(id string) bool {
	return slices.ContainsFunc(barrierSpells, func(s StorySpell) bool { return s.ID == id })
}

// CircleTypes are the creature types that Magic Circle can stop.
func CircleTypes() []string { return EvilWardTypes(DispelEvilAndGoodSpell) }

// BarrierStops reports a barrier that keeps a creature of a type from passing.
// kinds are the types that the caster of a Magic Circle chose. Nothing is stopped by
// guesswork: a creature of no known type passes.
func BarrierStops(spell string, kinds []string, creatureType string) bool {
	switch spell {
	case MagicCircleSpell:
		return slices.Contains(kinds, creatureType)
	case AntilifeShellSpell:
		return creatureType != "" && creatureType != "construct" && creatureType != "undead"
	}
	return false
}

// barrierEffect is what a casting of a barrier with choice at slot does.
func barrierEffect(id, choice string, slot int) string {
	switch id {
	case MagicCircleSpell:
		does := "A creature of those types can't willingly enter it by nonmagical means, has Disadvantage on attack rolls against anyone inside, and can't possess, charm or frighten them. Cast in reverse, the circle keeps such creatures in and protects everyone outside."
		switch choice {
		case CircleKeepsOut:
			does = "A creature of those types can't willingly enter it by nonmagical means, has Disadvantage on attack rolls against anyone inside, and can't possess, charm or frighten them."
		case CircleKeepsIn:
			does = "A creature of those types can't willingly leave it by nonmagical means, has Disadvantage on attack rolls against anyone outside, and can't possess, charm or frighten them."
		}
		return "Glowing runes ring the ground: a cylinder of magic, 20 feet tall, reaches 10 feet from its middle. It works on the types of creatures that the caster chooses. " + does + " One that uses teleportation or interplanar travel to pass makes a Charisma saving throw first."
	case GlobeSpell:
		return fmt.Sprintf("A shimmering barrier appears 10 feet around the caster and stays where it is. A spell of level %d or lower that is cast from outside it has no effect on anything inside, and its area leaves out the space inside.", GlobeStops(slot))
	}
	return ""
}
