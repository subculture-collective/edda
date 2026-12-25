package srd521

import (
	"maps"
	"slices"
)

// The webs of Web, the plants of Entangle and the tentacles of Black Tentacles hold a
// creature Restrained in their area (SRD 5.2.1 PDF pp. 113, 128 and 174; adapted, see
// Attribution). It can take an action to get free with a Strength (Athletics) check
// against the caster's spell save DC. Outside a fight it tries every SaveSeconds.

// zoneHolds are those spells, with the trusted source of the condition.
var zoneHolds = map[string]string{
	WebSpell:            WebSource,
	EntangleSpell:       EntangleSource,
	BlackTentaclesSpell: BlackTentaclesSource,
}

const escapesEffect = "Who is held is Restrained: its Speed is 0, attack rolls against it have Advantage, and its own attack rolls and Dexterity saving throws have Disadvantage. It tries to break free about every 6 seconds of game time. The rules roll that and say when it gets free. The spell itself goes on without it."

func init() {
	for spell := range zoneHolds {
		heldEffects[spell] = escapesEffect
	}
}

// HoldsInZone reports a spell whose area holds creatures until they break free.
func HoldsInZone(spell string) bool { return zoneHolds[spell] != "" }

// ZoneHold is the Restrained instance of whoever the area of this casting holds.
func ZoneHold(spell, cast string) ConditionInstance {
	source := zoneHolds[spell]
	return ConditionInstance{ID: EscapableInstancePrefix(source) + cast, Condition: ConditionRestrained, Source: source}
}

// ZoneHoldSources are the trusted sources of the conditions that such areas give.
func ZoneHoldSources() []string { return slices.Sorted(maps.Values(zoneHolds)) }

// ZoneHoldName is what holds a creature in the area of the spell.
func ZoneHoldName(spell string) string {
	return map[string]string{WebSpell: "webs", EntangleSpell: "plants", BlackTentaclesSpell: "tentacles"}[spell]
}
