package srd521

import (
	"slices"
	"strings"
)

// The directed spells make something that their caster takes a Magic action to direct
// on later turns: Control Water, Faithful Hound and Project Image (SRD 5.2.1 PDF
// pp. 119, 129 and 156; adapted, see Attribution).
const (
	ControlWaterSpell  = "control-water"
	FaithfulHoundSpell = "faithful-hound"
	ProjectImageSpell  = "project-image"

	// The effects of Control Water.
	WaterFlood    = "flood"
	WaterWave     = "wave"
	WaterPart     = "part-water"
	WaterRedirect = "redirect-flow"
	WaterWhirl    = "whirlpool"
	// waterAgain starts the later use that has Control Water do one of them.
	waterAgain = "again-"

	// WhirlpoolSwim is the attempt of a creature to swim away from the whirlpool.
	WhirlpoolSwim = "swim-away"
	// WaveCapsizes is the chance in 100 that the wave turns a vehicle over.
	WaveCapsizes = 25

	// StoryHound moves the hound, and StoryImage directs the image.
	StoryHound = "move-hound"
	StoryImage = "direct-image"
	// HoundReach is how far the hound bites, and HoundMove how far it goes when its
	// caster sends it.
	HoundReach = 5
	HoundMove  = 30

	// SelfStatuetteID is Project Image's component.
	SelfStatuetteID       = "statuette-of-yourself"
	ProjectImageStatuette = 5
)

var directedSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: ControlWaterSpell, Label: "Control Water", Level: 4, Casting: CastingAction, Concentration: 600, RangeFeet: 300, Somatic: true, MaterialText: "a mixture of water and dust"}, Ward: true,
		Asks: "The water you control, and what you do with it"},
	{CohortSpell: CohortSpell{ID: FaithfulHoundSpell, Label: "Faithful Hound", Level: 4, Casting: CastingAction, RangeFeet: 30, Somatic: true, MaterialText: "a silver whistle"}, Seconds: 8 * storyHour, Here: true, Ward: true,
		Asks: "The space where the hound stands, and the password", Check: "Is that space free, in sight and within 30 feet?"},
	{CohortSpell: CohortSpell{ID: ProjectImageSpell, Label: "Project Image", Level: 7, Casting: CastingAction, Concentration: storyDay, RangeFeet: 500 * 5280, Somatic: true, MaterialText: "a statuette of yourself worth 5+ GP", Costly: true}, Ward: true,
		Asks: "The place where your image appears, and what it does there", Check: "Have you seen that place before, and is it within 500 miles of you?"},
}

// waterEffects are what Control Water can do, with the water each needs and what it
// does.
var waterEffects = []struct{ id, label, needs, does string }{
	{WaterFlood, "Flood: standing water rises", "standing water in it",
		"All standing water in the area rises by as much as 20 feet. It stays that high until the spell ends or the caster chooses a different effect."},
	{WaterWave, "Flood: a wave crosses a large body of water", "part of a large body of water in it",
		"A wave 20 feet tall travels from one side of the area to the other and crashes there. It carries vehicles of Huge size or smaller in its path along to the other side, and each that it strikes has a 25 percent chance of capsizing. The wave comes again at the start of each of the caster's turns, until the spell ends or the caster chooses a different effect."},
	{WaterPart, "Part Water: a trench through the water", "water in it to part",
		"The water parts, and a trench runs across the area with a wall of water on either side. It stays until the spell ends or the caster chooses a different effect. Then the water slowly fills it over the next round."},
	{WaterRedirect, "Redirect Flow: flowing water goes where you want", "flowing water in it",
		"Flowing water in the area moves in the direction that the caster chooses, even over obstacles, up walls or in other unlikely directions. Beyond the area it flows as the terrain has it. It goes on until the spell ends or the caster chooses a different effect."},
	{WaterWhirl, "Whirlpool: it pulls and batters who is in the water", "water at least 50 feet square and 25 feet deep in it",
		"A whirlpool turns in the middle of the area, 5 feet wide at its base, up to 50 feet wide at the top and 25 feet tall. A creature in the water within 25 feet of it is pulled 10 feet toward it. A creature that enters the whirlpool for the first time on a turn, or ends its turn there, makes a Strength saving throw and takes 2d8 Bludgeoning damage, or half as much on a success. It swims away only if it takes an action to do so and succeeds on a Strength (Athletics) check against the caster's spell save DC. The whirlpool lasts until the spell ends or the caster chooses a different effect."},
}

// WaterAgain is the effect that a later use of Control Water chooses, or "".
func WaterAgain(choice string) string {
	effect, ok := strings.CutPrefix(choice, waterAgain)
	if !ok || !slices.ContainsFunc(waterEffects, func(w struct{ id, label, needs, does string }) bool { return w.id == effect }) {
		return ""
	}
	return effect
}

// directedChoices are the ways to cast a directed spell.
func directedChoices(id string) []SpellChoice {
	if id != ControlWaterSpell {
		return nil
	}
	out := []SpellChoice{}
	for _, w := range waterEffects {
		out = append(out, SpellChoice{ID: w.id, Label: w.label})
	}
	return out
}

// waterUses are the later uses of Control Water: the same effect again, or another.
func waterUses() []SpellChoice {
	out := []SpellChoice{}
	for _, w := range waterEffects {
		out = append(out, SpellChoice{ID: waterAgain + w.id, Label: w.label + " (Magic action)", Slotless: true})
	}
	return out
}

// waterCheck is the question that decides what Control Water can do with choice.
func waterCheck(choice string) string {
	again := WaterAgain(choice)
	for _, w := range waterEffects {
		switch w.id {
		case choice:
			return "Is that area a Cube of at most 100 feet on each side, within 300 feet, with " + w.needs + "?"
		case again:
			return "Is that in the area you already control, with " + w.needs + "?"
		}
	}
	return ""
}

// directedEffect is what a directed spell does with choice.
func directedEffect(id, choice string) string {
	switch id {
	case ControlWaterSpell:
		out := "The caster controls the water in a Cube of up to 100 feet on each side."
		for _, w := range waterEffects {
			if w.id == choice || w.id == WaterAgain(choice) {
				return out + " " + w.does
			}
		}
		return out + " It rises, sends a wave, parts, flows another way or turns into a whirlpool. On later turns the caster takes a Magic action to repeat the effect or choose a different one."
	case FaithfulHoundSpell:
		return "A phantom watchdog that only the caster can see stands where they put it. It is intangible and can't be harmed. It has Truesight within 30 feet, and barks loudly when a Small or larger creature comes within 30 feet of it without saying the password first. At the start of each of the caster's turns it bites one enemy within 5 feet of it, which makes a Dexterity saving throw or takes 4d8 Force damage. The caster takes a Magic action to move it up to 30 feet. The spell ends if the two are more than 300 feet apart."
	case ProjectImageSpell:
		return "An illusory copy of the caster appears in a place they have seen before, up to 500 miles away. It looks and sounds like them, but things pass through it. The caster sees through its eyes and hears through its ears. As a Magic action they move it up to 60 feet and have it gesture, speak and behave as they like. A creature that takes a Study action to examine it sees through it with a successful Intelligence (Investigation) check against the caster's spell save DC, and then hears its noise as hollow. The spell ends if the image takes any damage."
	}
	return ""
}

// directedStrike is what a directed spell does to a creature or a vehicle. part is
// WhirlpoolSwim for one that swims away from the whirlpool.
func directedStrike(id, choice, part string) (WardStrike, bool) {
	switch {
	case id == ControlWaterSpell && choice == WaterWhirl && part == "":
		return WardStrike{Name: "the whirlpool", Source: id, Ability: "strength", Damage: []DamageDice{{"bludgeoning", 2, 8}}, Half: true}, true
	case id == ControlWaterSpell && choice == WaterWhirl && part == WhirlpoolSwim:
		return WardStrike{Name: "the whirlpool", Source: id, Ability: "strength", Check: "athletics", Does: "It pulls away and can swim off.", Told: true}, true
	case id == ControlWaterSpell && choice == WaterWave && part == "":
		return WardStrike{Name: "the wave", Source: id, Vehicles: true, Told: true}, true
	case id == FaithfulHoundSpell && part == "":
		return WardStrike{Name: "the hound", Source: id, Ability: "dexterity", Damage: []DamageDice{{"force", 4, 8}}, One: true, Told: true}, true
	case id == ProjectImageSpell && part == "":
		return WardStrike{Name: "the image", Source: id, Ability: "intelligence", Check: "investigation", Does: "It sees that the image is an illusion, can see through it, and hears its noise as hollow.", Told: true}, true
	}
	return WardStrike{}, false
}

// directedSets are the parts of a directed spell that a creature can set off.
func directedSets(id, choice string) []string {
	out := []string{}
	for _, part := range []string{"", WhirlpoolSwim} {
		if _, ok := directedStrike(id, choice, part); ok {
			out = append(out, part)
		}
	}
	return out
}
