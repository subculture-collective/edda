package game

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// The third spell-coverage wave's casting rules, as the preview words them.
func init() {
	for id, text := range map[string]string{
		srd521.MirrorImageSpell:        "Self, 1 minute, no Concentration: three illusory duplicates of you appear in your space. Each time a creature hits you with an attack roll, roll a d6 for each duplicate you have left; if any shows 3 or higher, one duplicate is hit instead of you and is destroyed. The duplicates ignore all other damage and effects, and the spell ends when the last one is destroyed. An attacker that is Blinded or has Blindsight or Truesight is not fooled. Casting it again replaces the earlier duplicates. Encounter only.",
		srd521.FireShieldSpell:         "Self, 10 minutes, no Concentration: you shed Bright Light in a 10-foot radius and Dim Light 10 feet further. Choose a warm shield (Resistance to Cold damage) or a chill shield (Resistance to Fire damage). Whenever a creature within 5 feet of you hits you with a melee attack roll, it takes 2d8 Fire damage from a warm shield or 2d8 Cold damage from a chill shield; this costs no Reaction. Encounter only.",
		srd521.ExpeditiousRetreatSpell: "A Bonus Action, Concentration up to 10 minutes: you take the Dash action now (your Speed again in movement this turn), and for the duration you can take the Dash action as a Bonus Action. Encounter only.",
		srd521.BestowCurseSpell:        "A creature you touch makes a Wisdom saving throw, Concentration up to 1 minute (10 minutes with a level 4 slot), or is cursed with one effect of your choice: Disadvantage on ability checks and saving throws with one ability (Edda rolls an NPC's saving throws, not its ability checks); Disadvantage on attack rolls against you; a Wisdom saving throw at the start of each of its turns or it takes the Dodge action on that turn; or 1d8 Necrotic damage more when you damage it with an attack roll (a spell attack, a weapon attack or an Unarmed Strike; the damage of a saving-throw spell adds none yet). A slot of level 5 or higher needs no Concentration and lasts 8 hours (level 5 or 6), 24 hours (level 7 or 8) or until dispelled (level 9); Edda holds an effect to the end of the encounter, so the curse then lasts to the end of it, and casting another spell does not end it. Encounter only.",
		srd521.ConfusionSpell:          "A ruled 10-foot-radius Sphere within 90 feet (5 feet more for each slot level above 4), Concentration up to 1 minute. Each creature in it makes a Wisdom saving throw. On a failure it can't take Bonus Actions or Reactions and, at the start of each of its turns, rolls a d10: 1 it takes no action and moves in a random direction (Edda has no map to apply the move); 2 to 6 no move and no action; 7 or 8 no move and one melee attack against a creature within reach, or no action if none is; 9 or 10 it chooses its behavior. At the end of each of its turns it saves again, a success ending the spell on it. The turn table is played for the encounter's foes only; a creature outside the encounter saves and the receipt says no turn order is tracked for it. An ally within a foe's reach is not a candidate for its attack.",
		srd521.HasteSpell:              "Yourself, within 30 feet and willing, Concentration up to 1 minute: your Speed is doubled, you gain +2 Armor Class and Advantage on Dexterity saving throws, and on each of your turns you have one extra action that can be used only to make one attack with the Attack action, or to Dash, Disengage, Hide or Utilize (a Signal Whistle). Encounter only. When the spell ends the creature is Incapacitated with a Speed of 0 until the end of its next turn.",
	} {
		cohortRules[id] = text
	}
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.MirrorImageSpell, srd521.FireShieldSpell, srd521.ExpeditiousRetreatSpell, srd521.HasteSpell, srd521.BestowCurseSpell, srd521.ConfusionSpell)
}

// prepareCoverage3 offers the caster as the one target of a third-wave spell,
// which needs an active encounter: its effect is read on the foes' attacks and
// on the caster's turns, which are tracked only there.
func prepareCoverage3(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int) (string, error) {
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if _, strikes := srd521.ElementalStrike(plan.Choice); strikes {
		if srd521.MinorElementalsSlot(casting.Concentration, now) == 0 {
			return plan.Spell.Label + " concentration is required.", nil
		}
		return "", nil
	}
	if encounter == nil || encounter.Status != "active" {
		plan.Targets = nil
		return plan.Spell.Label + " needs an active encounter: its effect is read on the attacks against you and on your turns, which are tracked only there.", nil
	}
	return "", nil
}
