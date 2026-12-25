package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// The sixth spell-coverage wave's casting rules, as the preview words them.
func init() {
	cohortRules[srd521.IrresistibleDanceSpell] = "A creature you can see within 30 feet makes a Wisdom saving throw, Concentration up to 1 minute. On a success it dances comically until the end of its next turn and must spend all its movement dancing in place, so its Speed is 0. On a failed save it is Charmed while you concentrate: it dances in place, has Disadvantage on Dexterity saving throws and attack rolls, attacks against it have Advantage, and it may spend its action on each turn repeating the save to end the spell on itself. In a fight it reaches your foes." + laterSaves
	cohortRules[srd521.ConjureMinorElementalsSpell] = "Self, Concentration up to 10 minutes: spirits flit around you in a 15-foot Emanation. Until the spell ends, an attack you make (with a weapon, a spell attack roll or an Unarmed Strike) deals an extra 2d8 damage (1d8 more for each slot level above 4) when it hits a creature in the Emanation. The damage is Fire until you choose Acid, Cold or Lightning, which you can do before each attack without an action; a weapon attack can also name its own type with +elemental-acid, +elemental-cold, +elemental-fire or +elemental-lightning. The Emanation is Difficult Terrain for enemies on an explicitly ruled ground path. The spirits themselves are not played. Encounter only."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.IrresistibleDanceSpell, srd521.ConjureMinorElementalsSpell)
}

// elementalsNote says what the caster's live Conjure Minor Elementals adds to an attack
// that names damageType, or else has the type the caster chose last. It is "" when the
// spell isn't live.
func elementalsNote(sheet *srd521.CharacterSheet, now int, damageType string) string {
	slot := srd521.MinorElementalsSlot(sheet.Concentration, now)
	if slot == 0 {
		return ""
	}
	if damageType == "" {
		damageType = srd521.MinorElementalsType(sheet.Concentration)
	}
	return fmt.Sprintf("Conjure Minor Elementals: a hit on a creature within %d feet of you deals an extra %dd8 %s damage, doubled on a Critical Hit.", srd521.MinorElementalsEmanationFeet, srd521.MinorElementalsDice(slot), damageType)
}
