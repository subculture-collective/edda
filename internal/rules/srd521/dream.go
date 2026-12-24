package srd521

import (
	"encoding/json"
	"strings"
)

// Dream sends a messenger into the dreams of a creature that can be anywhere on
// the same plane (SRD 5.2.1 PDF p. 126; adapted, see Attribution). It is a story
// spell: the storyteller says whether the creature sleeps, and plays what is said
// in the dream.
const (
	DreamSpell = "dream"

	// DreamVisit talks with the sleeper, and DreamNightmare frightens it.
	DreamVisit     = "visit"
	DreamNightmare = "nightmare"
	// StoryEnterDream enters the dreams of a creature that has fallen asleep since
	// the casting.
	StoryEnterDream = "enter-dream"

	// NightmareWords is how many words a terrifying messenger can say.
	NightmareWords = 10
	// NightmareKey holds, in a sleeper's properties, what a nightmare does to it.
	NightmareKey = "srd521_nightmare"
	// nightmareTold is how long after waking the storyteller hears of it.
	nightmareTold = storyDay

	// DreamSource is the source of the messenger's trance.
	DreamSource = prefix + "spells/" + DreamSpell
)

var dreamSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: DreamSpell, Label: "Dream", Level: 5, Casting: CastingMinute, Somatic: true, MaterialText: "a handful of sand"}, Seconds: 8 * storyHour,
		Effect: "A messenger, who is the caster or a willing creature the caster touches, falls into a trance and enters the dreams of a creature the caster knows on the same plane. They can talk for as long as it sleeps, and the messenger shapes the dream: its landscapes, objects and other images. The sleeper recalls the dream perfectly when it wakes. If it is awake, the messenger knows that, and can wait for it to sleep or end the spell. In the trance the messenger is Incapacitated and has a Speed of 0. They can leave it at any time, and that ends the spell."},
}

// NightmareSays reports a message a terrifying messenger has the words for.
func NightmareSays(message string) bool {
	n := len(strings.Fields(message))
	return n > 0 && n <= NightmareWords
}

// Nightmare is what a creature takes from a nightmare it failed to save against:
// no benefit from its rest, and Psychic damage when it wakes.
type Nightmare struct {
	CastID   string `json:"cast_id"`
	CasterID string `json:"caster_id"`
	Message  string `json:"message"`
	// Damage is what it takes, with its stat block's defenses applied.
	Damage int `json:"damage"`
	// Wakes is the campaign second at which it wakes, and Woke when it did.
	Wakes int  `json:"wakes"`
	Woke  *int `json:"woke,omitempty"`
}

// DecodeNightmare reads the nightmare a creature had, while the story still has
// to know of it.
func DecodeNightmare(properties []byte, now int) (Nightmare, bool) {
	var stored struct {
		Nightmare *Nightmare `json:"srd521_nightmare"`
	}
	if json.Unmarshal(properties, &stored) != nil || stored.Nightmare == nil {
		return Nightmare{}, false
	}
	n := *stored.Nightmare
	return n, n.Woke == nil || now < *n.Woke+nightmareTold
}

// RollNightmare rolls the damage of a nightmare on a creature with block.
func RollNightmare(block Monster, dice Dice) (rolls []int, damage int, err error) {
	rolls, total, err := RollCohortDice(3, 6, dice)
	if err != nil {
		return nil, 0, err
	}
	amount, resists := StatBlockDamage(block, "psychic", total)
	damage, _, err = ApplyResistance(resists, DamagePart{Type: "psychic", Amount: amount})
	return rolls, damage, err
}
