package game

import "git.subcult.tv/subculture-collective/edda/internal/rules/srd521"

// The casting rules of the class-list spells of this wave, as the preview words
// them.
func init() {
	cohortRules[srd521.LightSpell] = "Touch one object you carry or that is unattended. It sheds Bright Light in a 20-foot radius and Dim Light 20 feet further for 1 hour, in the color you choose. Covering it with something opaque blocks the light. The spell ends if you cast it again."
	cohortRules[srd521.ForesightSpell] = "One minute of casting. A willing creature you touch, for 8 hours: Advantage on D20 Tests, and other creatures have Disadvantage on attack rolls against it. The spell ends early if you cast it again. Edda’s limit: yourself and your own characters."
	cohortRules[srd521.MindBlankSpell] = "A willing creature you touch, for 24 hours: Immunity to Psychic damage and the Charmed condition. Nothing senses its emotions or alignment, reads its thoughts or finds it by magic; Edda states that part and the narrator applies it. Edda’s limit: yourself and your own characters."
	cohortRules[srd521.HeroesFeastSpell] = "Ten minutes of casting, then an hour to eat. Up to twelve guests near you each gain, for 24 hours, Resistance to Poison damage, Immunity to the Frightened and Poisoned conditions, and 2d10 more Hit Point maximum and Hit Points, rolled for each. Consumes a gem-encrusted bowl worth 1,000+ GP. A second feast doesn't add to the first: the better one applies. Edda’s limit: yourself and your own characters; the feast's 10-foot space beside you is not checked."
	cohortRules[srd521.HolyAuraSpell] = "Creatures you choose within 30 feet, Concentration up to 1 minute. While they are within 30 feet of you they have Advantage on all saving throws, and attack rolls against them have Disadvantage. A Fiend or an Undead that hits one with a melee attack makes a Constitution saving throw or is Blinded until the end of its next turn. Needs a reliquary worth 1,000+ GP, which you keep. In an encounter you choose yourself and the allies on your side."
	cohortRules[srd521.SpiderClimbSpell] = "A willing creature you touch (one more for each slot level above 2) climbs walls and ceilings with its hands free and has a Climb Speed equal to its Speed, for up to 1 hour of concentration. Edda’s limit: yourself and your own characters."
	cohortRules[srd521.SanctuarySpell] = "A creature within 30 feet, for 1 minute without concentration: a creature that targets it with an attack roll or a damaging spell must succeed on a Wisdom saving throw against your spell save DC, or it loses the attack or spell. Areas of effect still reach the target. The spell ends when the target makes an attack roll, casts a spell or deals damage. Edda’s limits: yourself and your own characters, and only yourself in an encounter; a creature that fails the save loses the attack rather than choosing another target."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.SanctuarySpell, srd521.MindBlankSpell, srd521.HolyAuraSpell, srd521.SpiderClimbSpell)
}
