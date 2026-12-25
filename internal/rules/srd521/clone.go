package srd521

// Clone grows an inert duplicate of a living creature, whose soul comes to it when the
// creature dies (SRD 5.2.1 PDF p. 115; adapted, see Attribution). The casting is over
// at once, and Edda keeps track of the duplicate on the caster's sheet.
const (
	CloneSpell = "clone"
	CloneLabel = "Clone"

	// CloneSameAge and CloneYounger are the ages the finished clone can have.
	CloneSameAge = "same-age"
	CloneYounger = "younger"

	// StoryWake is the soul's passage into its clone, and StoryGather brings back what
	// the old body carried. Neither takes an action.
	StoryWake   = "wake"
	StoryGather = "gather"

	// CloneGrows is how long a clone takes to finish growing.
	CloneGrows = 120 * storyDay

	CloneDiamondMinGP = 1000
	CloneVesselMinGP  = 2000
	// SealableVesselID is the item that a clone grows in.
	SealableVesselID = "sealable-vessel"
)

var cloneSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: CloneSpell, Label: CloneLabel, Level: 8, Casting: CastingHour, RangeFeet: 5, Somatic: true, MaterialText: "a diamond worth 1,000+ GP, consumed, and a sealable vessel worth 2,000+ GP that can hold the creature", Costly: true}, Stays: true,
		Asks: "Where the vessel stands, and how old a younger clone is", Check: "Is that creature alive, and do you touch it or at least 1 cubic inch of its flesh? Can the vessel hold it, and is it sealed there?"},
}

func cloneChoices(id string) []SpellChoice {
	if id != CloneSpell {
		return nil
	}
	return []SpellChoice{{ID: CloneSameAge, Label: "A clone of the same age"}, {ID: CloneYounger, Label: "A younger clone"}}
}

func cloneUses() []SpellChoice {
	return []SpellChoice{{ID: StoryWake, Label: "The soul of the dead goes to the clone (no action)", Slotless: true}, {ID: StoryGather, Label: "Take back what the old body carried (no action)", Slotless: true}}
}

// cloneUse reports a later use of Clone.
func cloneUse(choice string) bool { return choice == StoryWake || choice == StoryGather }

// cloneAsks is what the player says of a later use of Clone.
func cloneAsks(choice string) string {
	if choice == StoryWake {
		return "How the creature died, and why its soul wants to come back"
	}
	return "How you reach the old body and what it carried"
}

// cloneCheck is the question that decides a later use of Clone.
func cloneCheck(choice string) string {
	if choice == StoryWake {
		return "Is the soul free and willing to come, and is the vessel undisturbed since the casting?"
	}
	return "Are its belongings still there, and can you take them? If somebody took some of them, answer no, and hand out in the story what is left."
}

func cloneEffect(choice string) string {
	switch choice {
	case StoryWake:
		return "The creature's soul comes to its clone, which opens its eyes in the vessel. The clone is the creature, with the same personality, memories and abilities, and has none of its equipment. The old body can't be brought back to life."
	case StoryGather:
		return "What the creature carried when it died is with it again."
	}
	age := "It has the creature's age, or is younger if the caster chooses."
	switch choice {
	case CloneSameAge:
		age = "It has the creature's age."
	case CloneYounger:
		age = "It is younger than the creature."
	}
	return "An inert duplicate of a living creature grows in the sealed vessel and is finished after 120 days. " + age + " It lasts as long as nobody disturbs the vessel. If the creature dies after that, its soul goes to the clone if it is free and willing to come."
}
