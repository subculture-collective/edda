package game

import "git.subcult.tv/subculture-collective/edda/internal/rules/srd521"

// The sixth spell-coverage wave's casting rules, as the preview words them.
func init() {
	cohortRules[srd521.IrresistibleDanceSpell] = "A creature you can see within 30 feet makes a Wisdom saving throw, Concentration up to 1 minute. On a success it dances comically until the end of its next turn and must spend all its movement dancing in place, so its Speed is 0. A failed save's Charmed condition, with its dancing and repeated saves, is not played yet: a failed save leaves no effect. Encounter only."
	cohortRules[srd521.ConjureMinorElementalsSpell] = "Self, Concentration up to 10 minutes: spirits flit around you in a 15-foot Emanation. Until the spell ends, a weapon attack you make deals an extra 2d8 damage (1d8 more for each slot level above 4) when it hits a creature in the Emanation, of Acid, Cold, Fire or Lightning, your choice when you make the attack: add +elemental-acid, +elemental-cold, +elemental-fire or +elemental-lightning to the weapon attack. Spell attack rolls and Unarmed Strikes add no damage yet, and the Emanation's difficult terrain and the spirits themselves are not played. Encounter only."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.IrresistibleDanceSpell, srd521.ConjureMinorElementalsSpell)
}
