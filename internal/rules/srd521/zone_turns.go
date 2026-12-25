package srd521

import "slices"

// Some lasting areas do something to whoever enters them, starts a turn there or ends one
// there. In a fight the encounter follows those turns. Outside one the caster lets them
// come with NextTurn, 6 seconds at a time, and each creature there meets the area once.
//
// The areas around a creature, the conjured spirits and the spells without Concentration
// (Grease and Zone of Truth) do that only in a fight.
var zoneTurns = []string{
	BlackTentaclesSpell, BladeBarrierSpell, CloudkillSpell, FlamingSphereSpell, GustOfWindSpell, IncendiaryCloudSpell, InsectPlagueSpell,
	MoonbeamSpell, SleetStormSpell, SpikeGrowthSpell, StinkingCloudSpell, WallOfFireSpell, WallOfThornsSpell, WebSpell,
}

// ZoneTurns reports a spell whose area meets its creatures again on each later turn
// outside a fight.
func ZoneTurns(spell string) bool { return slices.Contains(zoneTurns, spell) }

// ZoneDamage is what the area of a spell cast with slot deals to one creature on a later
// turn, before its saving throw. Its Count is 0 for one that deals none.
func ZoneDamage(spell CohortSpell, slot int) DamageDice {
	area, ok := AreaSpellByID(spell.ID)
	rule, _ := ZoneRuleFor(spell.ID)
	if !ok || !rule.Damage && spell.ID != BlackTentaclesSpell || len(area.Damage) == 0 {
		return DamageDice{}
	}
	d := area.Damage[0]
	if !area.Fixed {
		d.Count += (slot - spell.Level) * max(1, area.SlotDice)
	}
	if rule.LaterType != "" {
		d.Type = rule.LaterType
	}
	return d
}

// ThornFeetMost is how far a creature can be said to travel over the thorns of a Spike
// Growth in 6 seconds.
const ThornFeetMost = 120

// ThornDamage is what the thorns of a Spike Growth deal to a creature that travels feet
// over them: 2d4 for every 5 feet.
func ThornDamage(feet int) DamageDice {
	return DamageDice{Count: feet / 5 * 2, Sides: 4, Type: "piercing"}
}
