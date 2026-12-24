package srd521

import "strings"

// Arcane Hand (SRD 5.2.1 PDF pp. 110-111; adapted, see Attribution): a level 5
// spell of Concentration. A Large hand of force appears within 120 feet and does
// one of four things. On a later turn a Bonus Action moves it up to 60 feet and
// lets it do another.
const (
	ArcaneHandSpell = "arcane-hand"

	// What the hand does.
	HandFist      = "clenched-fist"
	HandForce     = "forceful-hand"
	HandGrasp     = "grasping-hand"
	HandInterpose = "interposing-hand"
	// HandAgain starts the choice of a later use, and HandCrush crushes the
	// creature the hand holds.
	HandAgain = "hand-again-"
	HandCrush = "hand-crush"

	ArcaneHandRangeFeet = 120
	ArcaneHandMoveFeet  = 60
	ArcaneHandReachFeet = 5
	ArcaneHandAC        = 20
	arcaneHandLevel     = 5
	arcaneHandFistDice  = 5
	arcaneHandCrushDice = 4
	arcaneHandStep      = 2
)

var arcaneHandSpells = []CohortSpell{{ID: ArcaneHandSpell, Label: "Arcane Hand", Level: arcaneHandLevel, Casting: CastingAction, Concentration: 60, RangeFeet: ArcaneHandRangeFeet, Somatic: true, MaterialText: "an eggshell and a glove"}}

var handLabels = map[string]string{
	HandFist:      "Clenched Fist",
	HandForce:     "Forceful Hand",
	HandGrasp:     "Grasping Hand",
	HandInterpose: "Interposing Hand",
}

// HandLabel names what the hand does.
func HandLabel(does string) string { return handLabels[does] }

// HandChoice reads a choice of Arcane Hand: what the hand does, and whether a
// later turn's Bonus Action asks for it.
func HandChoice(choice string) (does string, later, ok bool) {
	if choice == HandCrush {
		return HandCrush, true, true
	}
	does, later = strings.CutPrefix(choice, HandAgain)
	return does, later, handLabels[does] != ""
}

// HandLater reports a later use of a live hand.
func HandLater(choice string) bool {
	_, later, ok := HandChoice(choice)
	return later && ok
}

func arcaneHandChoices(id string) []SpellChoice {
	if id != ArcaneHandSpell {
		return nil
	}
	out := []SpellChoice{
		{ID: HandFist, Label: "Clenched Fist: strike a creature"},
		{ID: HandForce, Label: "Forceful Hand: push a creature away"},
		{ID: HandGrasp, Label: "Grasping Hand: grapple a creature"},
		{ID: HandInterpose, Label: "Interposing Hand: cover from a creature"},
	}
	for _, c := range out[:4:4] {
		out = append(out, SpellChoice{ID: HandAgain + c.ID, Label: "Move the hand, " + c.Label + " (Bonus Action; no slot)", Slotless: true})
	}
	return append(out, SpellChoice{ID: HandCrush, Label: "Crush the creature the hand holds (Bonus Action; no slot)", Slotless: true})
}

// HandTooBig reports a creature of size that the hand can't push or grapple. It can
// strike a creature of any size, and shield the caster from it.
func HandTooBig(does, size string) bool {
	return (does == HandForce || does == HandGrasp) && size == "gargantuan"
}

// HandPushFeet is how far the Forceful Hand can push a creature: 5 feet, and 5
// more for each point of the caster's spellcasting ability modifier.
func HandPushFeet(modifier int) int { return max(0, 5+5*modifier) }

// HandFistDice is how many d8 the Clenched Fist rolls with the slot of the cast.
func HandFistDice(slot int) int {
	return arcaneHandFistDice + arcaneHandStep*max(0, slot-arcaneHandLevel)
}

// HandTakes is the damage that the hand takes from amount of one type. It is an
// object, so Poison and Psychic damage do nothing to it.
func HandTakes(amount int, damage string) int {
	return WallFacts{HP: 1, Immune: []string{"poison", "psychic"}}.Takes(amount, damage)
}

// HandCrushDice is how many d6 a crush rolls with the slot of the cast.
func HandCrushDice(slot int) int {
	return arcaneHandCrushDice + arcaneHandStep*max(0, slot-arcaneHandLevel)
}

// HandGrapple is the Grappled condition of a creature the hand of cast holds.
func HandGrapple(cast, creature string, dc int) ConditionInstance {
	return ConditionInstance{ID: ArcaneHandSpell + ":" + cast + ":" + creature, Condition: ConditionGrappled, Source: SourceID(ArcaneHandSpell), Creator: cast, Hand: GrappleHandMain, ReachFeet: ArcaneHandReachFeet, EscapeDC: dc}
}

// AttacksWith returns the attack a cast makes with this choice. Only the
// Clenched Fist of Arcane Hand attacks.
func AttacksWith(spell, choice string) (AttackSpell, bool) {
	if does, _, _ := HandChoice(choice); spell == ArcaneHandSpell && does != HandFist {
		return AttackSpell{}, false
	}
	return AttackSpellByID(spell)
}

const arcaneHandEffect = "A Large hand of shimmering magical force appears where you can see. It has AC 20 and as many Hit Points as your maximum, and it fills no space. It strikes, pushes, grapples or shields, and on later turns a Bonus Action moves it up to 60 feet and lets it do so again. The spell ends when the hand has no Hit Points left."

// arcaneHand is Arcane Hand as a lasting spell: the cohort path casts it, and
// the caster keeps the record of the hand's Hit Points.
func arcaneHand() (StorySpell, bool) {
	return StorySpell{CohortSpell: arcaneHandSpells[0], Effect: arcaneHandEffect}, true
}
