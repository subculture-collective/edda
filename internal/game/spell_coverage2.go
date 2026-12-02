package game

import "git.subcult.tv/subculture-collective/edda/internal/rules/srd521"

// The second spell-coverage wave's casting rules, as the preview words them.
func init() {
	for id, text := range map[string]string{
		srd521.GuidingBoltSpell:     "A ranged spell attack against a creature you can see within 120 feet: 4d6 Radiant damage on a hit, and 1d6 more for each slot level above 1. The next attack roll made against it before the end of your next turn has Advantage, whoever makes it. Outside an encounter no turn order ends the rider, so the receipt says so.",
		srd521.FaerieFireSpell:      "A ruled 20-foot Cube within 60 feet, Concentration up to 1 minute. Each creature in it makes a Dexterity saving throw; one that fails is outlined in blue, green or violet light and sheds Dim Light in a 10-foot radius. Attack rolls against it have Advantage for an attacker that can see it, and it can't benefit from the Invisible condition. Objects in the Cube are outlined too.",
		srd521.HarmSpell:            "A creature you can see within 60 feet makes a Constitution saving throw, taking 14d6 Necrotic damage on a failure and half as much on a success; a higher slot adds nothing. On a failure its Hit Point maximum is also reduced by the Necrotic damage it took, to a minimum of 1, until it finishes a Long Rest or another effect restores it. Creatures only: a character's maximum is lowered by Hit Point maximum reductions, which no spell here applies to a character.",
		srd521.HypnoticPatternSpell: "A ruled 30-foot Cube within 120 feet, Concentration up to 1 minute: a twisting pattern of colors appears for a moment. Each creature in it that can see the pattern makes a Wisdom saving throw; a Blinded creature makes none and is unaffected. On a failure it has the Charmed condition by you for the duration and, while Charmed, the Incapacitated condition and a Speed of 0. The spell ends on a creature that takes any damage, or that someone else shakes out of its stupor with an action (the option \"shake\", an action that spends no slot, for the nearest held creature within 5 feet). Encounter only, since a held creature's turns are tracked there.",
		srd521.SlowSpell:            "Up to six creatures you choose among those in a ruled 40-foot Cube within 120 feet, Concentration up to 1 minute: each makes a Wisdom saving throw. On a failure its Speed is halved, it takes a -2 penalty to Armor Class and Dexterity saving throws, it can't take Reactions, and it can make only one attack with its Attack action. At the end of each of its turns it saves again, a success ending the spell on it. Encounter only, and only the encounter's foes: an NPC takes no Bonus Action and casts no spell, so \"an action or a Bonus Action, not both\" and the 25 percent failure of a spell with a Somatic component have nothing to act on.",
		srd521.FearSpell:            "A ruled 30-foot Cone from you, Concentration up to 1 minute. Each creature in it makes a Wisdom saving throw. On a failure it drops whatever it is holding (Edda tracks no object an NPC holds) and has the Frightened condition for the duration. On each of its turns it must take the Dash action and move away from you by the safest route, unless there is nowhere to move; if it ends a turn in a space without line of sight to you, it saves again, and a success ends the spell on it. Encounter only.",
	} {
		cohortRules[id] = text
	}
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.GuidingBoltSpell, srd521.FaerieFireSpell, srd521.HarmSpell, srd521.HypnoticPatternSpell, srd521.FearSpell, srd521.SlowSpell)
}
