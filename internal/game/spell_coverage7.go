package game

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// The seventh spell-coverage wave's casting rules, as the preview words them.
func init() {
	cohortRules[srd521.EyebiteSpell] = "One visible creature within 60 feet makes a Wisdom save. A failure causes Asleep, Panicked or Sickened. While concentrating for up to 1 minute, spend a Magic action to choose again. A creature that saved against this casting cannot be chosen again."
	cohortRules[srd521.DominateBeastSpell] = "A Beast you can see within 60 feet makes a Wisdom saving throw, with Advantage while you or your allies fight it, or is Charmed by you while you concentrate: 1 minute with a level 4 slot, 10 minutes with level 5, 1 hour with level 6, 8 hours with level 7 or higher. It repeats the save each time it takes damage. In a fight you may command it on your turn at no action, or have it strike at once with its Reaction and yours; once it has done what you said it protects itself until you command it again. Outside a fight, say in the story what you command."
	cohortRules[srd521.DominatePersonSpell] = "A Humanoid you can see within 60 feet makes a Wisdom saving throw, with Advantage while you or your allies fight it, or is Charmed by you while you concentrate: 1 minute with a level 5 slot, 10 minutes with level 6, 1 hour with level 7, 8 hours with level 8 or higher. It repeats the save each time it takes damage. In a fight you may command it on your turn at no action, or have it strike at once with its Reaction and yours; once it has done what you said it protects itself until you command it again. Outside a fight, say in the story what you command."
	cohortRules[srd521.DominateMonsterSpell] = "A creature you can see within 60 feet makes a Wisdom saving throw, with Advantage while you or your allies fight it, or is Charmed by you while you concentrate: 1 hour with a level 8 slot, 8 hours with level 9. It repeats the save each time it takes damage. In a fight you may command it on your turn at no action, or have it strike at once with its Reaction and yours; once it has done what you said it protects itself until you command it again. Outside a fight, say in the story what you command."
	cohortRules[srd521.PrismaticSpraySpell] = "Each creature in a 60-foot Cone makes one Dexterity save. Rays 1–5 deal 12d6 damage, halved on a success. On a failure Indigo restrains and can petrify, and Violet blinds and can send the creature to another plane. An 8 selects two rays, rerolling any further 8s."
	cohortRules[srd521.DragonsBreathSpell] = "Bonus Action, touch one willing character, and choose Acid, Cold, Fire, Lightning or Poison. Until the spell ends the recipient can exhale a ruled 15-foot Cone with its own Magic action (dragons-breath:repeat, no slot): each creature makes a Dexterity saving throw, taking 3d6 of the chosen type on a failure and half on a success, 1d6 more for each slot level above 2."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.EyebiteSpell, srd521.DominateBeastSpell, srd521.DominatePersonSpell, srd521.DominateMonsterSpell, srd521.PrismaticSpraySpell, srd521.DragonsBreathSpell)
}

// Dominated is the live record of the creature caster's cast of a Dominate spell
// holds, or nil.
func Dominated(encounter *combat.Encounter, caster uuid.UUID, cast string) *combat.Affliction {
	if encounter == nil || encounter.Status != "active" {
		return nil
	}
	for i := range encounter.Afflictions {
		a := &encounter.Afflictions[i]
		if !srd521.IsDominateSpell(a.Spell) || a.CasterID != caster || a.CastID != cast {
			continue
		}
		for _, actor := range encounter.Actors {
			if actor.ID == a.TargetID && actor.HP > 0 {
				return a
			}
		}
	}
	return nil
}

// prepareDominateOrder offers a command for the dominated creature: itself for
// a movement order, and for a blow each other creature ruled within 5 feet of
// it.
func prepareDominateOrder(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int) (string, error) {
	blocked := plan.Spell.Label + " holds no creature to command."
	c := casting.Concentration
	if c == nil || c.Spell != plan.Spell.ID || c.StartedAt > now || c.ExpiresAt <= now {
		return blocked, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	thrall := Dominated(encounter, pc.ID, c.ID)
	if thrall == nil {
		return blocked, nil
	}
	if encounter.Active().ID != pc.ID {
		return "You give commands on your turn.", nil
	}
	reaction := plan.Choice == srd521.DominateReaction
	strikes := reaction || plan.Choice == srd521.DominateAttack
	plan.MaxTargets = 1
	for _, actor := range encounter.Actors {
		if actor.ID == thrall.TargetID {
			if reaction && (actor.ReactionSpent || actor.IsIncapacitated()) {
				return "It has no Reaction to take.", nil
			}
			if !strikes {
				plan.Targets = []CohortTarget{{ID: actor.ID, Kind: "creature", Name: actor.Name, HP: actor.HP}}
			}
			continue
		}
		if !strikes || actor.Player || actor.HP <= 0 {
			continue
		}
		if within, err := encounter.Within5(thrall.TargetID, actor.ID); err == nil && within {
			plan.Targets = append(plan.Targets, CohortTarget{ID: actor.ID, Kind: "creature", Name: actor.Name, HP: actor.HP})
		}
	}
	if reaction && (encounter.Reaction == nil || !encounter.Reaction.Available) {
		return "Your Reaction is spent.", nil
	}
	if len(plan.Targets) == 0 {
		return "No other creature is ruled within its reach.", nil
	}
	return "", nil
}
