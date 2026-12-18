package game

import "git.subcult.tv/subculture-collective/edda/internal/rules/srd521"

func init() {
	for id, text := range map[string]string{
		srd521.ViciousMockerySpell: "A creature you can see or hear within 60 feet makes a Wisdom saving throw or takes 1d6 Psychic damage, one more die at total levels 5, 11 and 17, and has Disadvantage on the next attack roll it makes before the end of its next turn. A success takes nothing. It has no Somatic or Material component. A heard-only encounter foe requires a current private hearing contact; its token and generic label disclose no identity.",
		srd521.HealingWordSpell:    "A Bonus Action: a visible creature within 60 feet regains 2d4 + your spellcasting modifier Hit Points, plus 1d4 for each slot level above 1. It has no Somatic or Material component.",
		srd521.PowerWordHealSpell:  "A visible creature within 60 feet regains all its Hit Points and is freed from the Charmed, Frightened, Paralyzed, Poisoned and Stunned conditions, from every source; its other conditions stay. Fixture restriction: yourself and your own characters. Option `stand`: in an encounter, a Prone target may also spend its Reaction to stand up; it never stands on its own.",
		srd521.PowerWordKillSpell:  "A visible creature within 60 feet with 100 Hit Points or fewer dies; one with more takes 12d12 Psychic damage after its Resistances. There is no saving throw. The receipt never states the creature's Hit Points. Creatures only.",
	} {
		cohortRules[id] = text
	}
}
