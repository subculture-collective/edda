package game

import "git.subcult.tv/subculture-collective/edda/internal/rules/srd521"

// The seventh spell-coverage wave's casting rules, as the preview words them.
func init() {
	cohortRules[srd521.EyebiteSpell] = "One visible creature within 60 feet makes a Wisdom save. A failure causes Asleep, Panicked or Sickened. While concentrating for up to 1 minute, spend a Magic action to choose again. A creature that saved against this casting cannot be chosen again."
	cohortRules[srd521.DominateBeastSpell] = "A Beast you can see within 60 feet makes a Wisdom saving throw, with Advantage while you or your allies fight it, or is Charmed by you while you concentrate: 1 minute with a level 4 slot, 10 minutes with level 5, 1 hour with level 6, 8 hours with level 7 or higher. It repeats the save each time it takes damage. Encounter only."
	cohortRules[srd521.DominatePersonSpell] = "A Humanoid you can see within 60 feet makes a Wisdom saving throw, with Advantage while you or your allies fight it, or is Charmed by you while you concentrate: 1 minute with a level 5 slot, 10 minutes with level 6, 1 hour with level 7, 8 hours with level 8 or higher. Your telepathic commands, the Reaction you may command it to take and its repeated save when it takes damage are not played yet. Encounter only."
	cohortRules[srd521.DominateMonsterSpell] = "A creature you can see within 60 feet makes a Wisdom saving throw, with Advantage while you or your allies fight it, or is Charmed by you while you concentrate: 1 hour with a level 8 slot, 8 hours with level 9. Your telepathic commands, the Reaction you may command it to take and its repeated save when it takes damage are not played yet. Encounter only."
	cohortRules[srd521.PrismaticSpraySpell] = "Each creature in a 60-foot Cone makes one Dexterity save. Rays 1–5 deal 12d6 damage, halved on a success. On a failure Indigo restrains and can petrify, and Violet blinds and can send the creature to another plane. An 8 selects two rays, rerolling any further 8s."
	cohortRules[srd521.DragonsBreathSpell] = "Bonus Action, touch one willing character, and choose Acid, Cold, Fire, Lightning or Poison. Until the spell ends the recipient can exhale a ruled 15-foot Cone with its own Magic action (dragons-breath:repeat, no slot): each creature makes a Dexterity saving throw, taking 3d6 of the chosen type on a failure and half on a success, 1d6 more for each slot level above 2."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.EyebiteSpell, srd521.DominateBeastSpell, srd521.DominatePersonSpell, srd521.DominateMonsterSpell, srd521.PrismaticSpraySpell, srd521.DragonsBreathSpell)
}
