package game

import "git.subcult.tv/subculture-collective/edda/internal/rules/srd521"

// The second spell-coverage wave's casting rules, as the preview words them.
func init() {
	for id, text := range map[string]string{
		srd521.GuidingBoltSpell: "A ranged spell attack against a creature you can see within 120 feet: 4d6 Radiant damage on a hit, and 1d6 more for each slot level above 1. The next attack roll made against it before the end of your next turn has Advantage, whoever makes it. Outside an encounter no turn order ends the rider, so the receipt says so.",
		srd521.FaerieFireSpell:  "A ruled 20-foot Cube within 60 feet, Concentration up to 1 minute. Each creature in it makes a Dexterity saving throw; one that fails is outlined in blue, green or violet light and sheds Dim Light in a 10-foot radius. Attack rolls against it have Advantage for an attacker that can see it, and it can't benefit from the Invisible condition. Objects in the Cube are outlined too.",
	} {
		cohortRules[id] = text
	}
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.GuidingBoltSpell, srd521.FaerieFireSpell)
}
