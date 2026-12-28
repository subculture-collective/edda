package srd521

import "fmt"

// Told item powers (SRD 5.2.1 PDF pp. 215–255) are what an item does in the story and not
// to a stat block: a wand that points at a secret door, or the mind-reading of a Crystal
// Ball. The storyteller plays them like a told spell (told_spells.go). Edda takes the
// charge, keeps the time, and rolls the save that a creature makes.

const (
	// SensorThoughts and SensorSuggestion are the spells that two Crystal Balls cast
	// through the sensor of their own Scrying.
	SensorThoughts   = "sensor-detect-thoughts"
	SensorSuggestion = "sensor-suggestion"
	// SendingStonesID is the pair, and StoneSending the spell that one stone casts to the
	// bearer of the other.
	SendingStonesID = "sending-stones"
	StoneSending    = "sending-stone-sending"

	WandOfSecretsID        = "wand-of-secrets"
	WandOfEnemyDetectionID = "wand-of-enemy-detection"

	sensorSees = "Does the sensor of the caster's Scrying see that creature, and is it within 30 feet of the sensor?"
)

// toldItem is a power of an item that the storyteller plays. casts is the spell that it
// casts, or "" for a power that casts none. Then gives says to its user what it does.
type toldItem struct {
	CohortSpell
	toldSpell
	casts, gives string
}

var toldItems = map[string]toldItem{
	SensorThoughts: {casts: DetectThoughtsSpell, CohortSpell: CohortSpell{Label: "Detect Thoughts through the sensor", Level: 2, Casting: CastingAction},
		toldSpell: toldSpell{StorySpell: StorySpell{Seconds: 60, Once: true, Needs: ScryingSpell, Asks: readsMind, Check: sensorSees, Tells: mindTells,
			Effect: "Through the sensor of their Scrying the caster reads what is most on a creature's mind. The spell needs no Concentration and ends with the Scrying."},
			Uses: []toldUse{
				{ID: CohortReadThoughtsAgain, Label: "Read what is on its mind now, or read another mind (Magic action)", Asks: readsMind},
				{ID: CohortProbeThoughts, Label: "Probe that mind deeper (Magic action): a Wisdom save ends the spell", Tells: "What you find there: its reasoning, its feelings, and something that looms large in its mind"}}}},
	SensorSuggestion: {casts: SuggestionSpell, CohortSpell: CohortSpell{Label: "Suggestion through the sensor", Level: 2, Casting: CastingAction},
		toldSpell: toldSpell{StorySpell: StorySpell{Seconds: 8 * storyHour, Once: true, Needs: ScryingSpell, Asks: "The creature, and what you suggest that it does, in at most 25 words",
			Check: sensorSees + " Can it hear and understand the caster, and does the suggestion sound achievable, without obviously harming the creature or its allies?",
			Saves: "wisdom", Resisted: "It isn't swayed.",
			Effect: "A creature near the sensor hears the caster's suggestion. It has the Charmed condition for 8 hours, or until the caster or their allies damage it, and does as was suggested as best it can. The spell ends once it has done that. It needs no Concentration and ends with the Scrying."}}},
	StoneSending: {casts: SendingSpell, CohortSpell: CohortSpell{Label: "Sending to the other stone", Level: 3, Casting: CastingAction},
		toldSpell: toldSpell{StorySpell: StorySpell{Message: true, Asks: "Who bears the other stone, as far as you know",
			Check:  "Does a creature bear the other stone of the pair? If not, the caster knows it at once and casts nothing.",
			Tells:  "What the bearer answers, in at most 25 words, or nothing",
			Effect: "The bearer of the other stone hears the message in its mind, knows who sent it, and can answer in the same way at once."}}},
	WandOfSecretsID: {gives: "if a secret door or a trap is within 60 feet of you, the wand pulses and points at the nearest one", CohortSpell: CohortSpell{Label: "Secret-finding", Casting: CastingAction},
		toldSpell: toldSpell{StorySpell: StorySpell{Tells: "Which secret door or trap within 60 feet is nearest, and in what direction the wand points, or that it does nothing because there is none",
			Effect: "If a secret door or a trap is within 60 feet, the wand pulses and points at the one that is nearest."}}},
	WandOfEnemyDetectionID: {gives: "for 1 minute, or until you stop holding the wand, you know the direction of the nearest creature within 60 feet that is Hostile to you, even one that is Invisible, ethereal, disguised or hidden, but not how far away it is", CohortSpell: CohortSpell{Label: "Enemy-finding", Casting: CastingAction},
		toldSpell: toldSpell{StorySpell: StorySpell{Seconds: 60, Once: true, Tells: "In what direction the nearest creature is that is Hostile to the caster and within 60 feet, even one that is Invisible, ethereal, disguised or hidden, or that there is none. Don't say how far away it is",
			Effect: "The holder knows the direction of the nearest creature that is Hostile to them and within 60 feet, but not how far away it is. Invisible, ethereal, disguised and hidden creatures count too. It ends if they stop holding the wand."},
			Uses: []toldUse{{ID: CohortSense, Label: "Follow the wand again (no action)"}}}},
}

func init() {
	for id, item := range toldItems {
		item.CohortSpell.ID, item.CohortSpell.NoVerbal = id, true
		itemPowers[id], toldSpells[id] = item.CohortSpell, item.toldSpell
	}
}

// IsToldItem reports a power of an item, or a spell only an item casts, that the
// storyteller plays.
func IsToldItem(id string) bool { _, ok := toldItems[id]; return ok }

// itemCasts is the spell that an item's own way of casting it stands for, or id itself.
func itemCasts(id string) string {
	if casts := toldItems[id].casts; casts != "" {
		return casts
	}
	return id
}

// Unmet is why a power that works through another live spell of its user's can't be used
// now, or "".
func (s StorySpell) Unmet(live func(spell string) bool) string {
	if s.Needs == "" || live(s.Needs) {
		return ""
	}
	return fmt.Sprintf("%s works through your %s, which isn't active now.", s.Label, ConcentrationLabel(s.Needs))
}
