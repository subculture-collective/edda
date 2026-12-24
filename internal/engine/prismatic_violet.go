package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmPrismaticViolet(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, caster domain.PlayerCharacter, target game.CohortTarget, e *combat.Encounter, rayID string, dc int, dice srd521.Dice, destination uuid.UUID) (string, error) {
	if caster.CurrentLocationID == nil || destination == uuid.Nil {
		return "", ErrActionRefresh
	}
	return startViolet(ctx, tx, campaign, e, combat.VioletRay{Instance: violetInstance(srd521.PrismaticSpraySpell, rayID), Caster: caster.ID, Target: target.ID, DC: dc, Origin: *caster.CurrentLocationID, Destination: destination}, target.Kind == "character", dice)
}

func violetInstance(spell, rayID string) srd521.ConditionInstance {
	return srd521.ConditionInstance{ID: spell + ":violet:" + rayID, Condition: srd521.ConditionBlinded, Source: srd521.SourceID(spell)}
}

// startViolet blinds a creature until its Wisdom save at the start of the caster's
// next turn.
func startViolet(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, e *combat.Encounter, ray combat.VioletRay, character bool, dice srd521.Dice) (string, error) {
	// A bystander outside initiative has no actor. Its pending instance is
	// held in the encounter until the caster's very next turn.
	actor := encounterActor(e, ray.Target)
	if actor != nil || character {
		enc := e
		if actor == nil {
			enc = nil
		}
		applied, err := ApplyConditionInstance(ctx, tx, campaign, ray.Target, enc, ray.Instance, dice)
		if err != nil {
			return "", err
		}
		if !applied.Applied {
			return "is immune to Blinded", nil
		}
	}
	e.Violet = append(e.Violet, ray)
	return "is Blinded until a Wisdom save at the start of your next turn", nil
}

// Both Wisdom outcomes end this ray's Blinded instance. All rolls, removals
// and plane changes commit with the action that returned play to the caster.
func (r *emanationRun) violetTurn(ctx context.Context, e *combat.Encounter) error {
	if len(e.Violet) == 0 || !e.Active().Player {
		return nil
	}
	var moves []combat.VioletRay
	for _, v := range e.Violet {
		if v.Caster != e.Active().ID || !isPrismatic(v.Instance.Source) || v.Instance.Condition != srd521.ConditionBlinded {
			return ErrActionRefresh
		}
		var alive, character bool
		err := r.tx.QueryRow(ctx, `SELECT alive AND hp>0,false FROM npcs WHERE campaign_id=$1 AND id=$2
			UNION ALL SELECT hp>0,true FROM player_characters WHERE campaign_id=$1 AND id=$2`, r.campaignID, v.Target).Scan(&alive, &character)
		if err != nil {
			return err
		}
		actor := encounterActor(e, v.Target)
		// A separate cure can remove the blindness early. The ray still
		// calls for its Wisdom save at the start of the caster's turn.
		if actor != nil || character {
			enc := e
			if actor == nil {
				enc = nil
			}
			_, _, _, conditions, err := conditionHolder(ctx, r.tx, r.campaignID, v.Target, enc)
			if err != nil {
				return err
			}
			if slices.Contains(conditions.Instances, v.Instance) {
				if _, err := ExpireConditionInstance(ctx, r.tx, r.campaignID, v.Target, enc, v.Instance.ID, v.Instance.Source); err != nil {
					return err
				}
			}
		}
		if !alive {
			continue
		}
		saver, err := saverFor(ctx, r.tx, r.campaignID, v.Caster, &v.Origin, v.Target, "wisdom", "none", v.DC, e)
		if err != nil {
			return err
		}
		roll, err := saver.Save.Roll(r.dice)
		if err != nil {
			return err
		}
		spell, what := srd521.PrismaticSpraySpell, "ray"
		if v.Instance.Source != srd521.PrismaticSpraySource {
			spell, what = srd521.PrismaticWallSpell, "layer"
		}
		note := fmt.Sprintf("Violet: %s %s (%v). This %s's Blinded condition ends.", actorName(e, v.Target), saveWord(roll.Success, "wisdom"), roll.Dice, what)
		if !roll.Success && !slices.ContainsFunc(moves, func(m combat.VioletRay) bool { return m.Target == v.Target }) {
			moves = append(moves, v)
			note += " The creature is transported to another plane."
		}
		r.areaSaves = append(r.areaSaves, &srd521.AreaSaveReceipt{
			RulesVersion: "srd-5.2.1", CastID: v.Instance.ID, Spell: spell,
			CreatureID: v.Target.String(), Creature: actorName(e, v.Target), Trigger: "turn-start",
			Success: roll.Success, Dice: roll.Dice, Reason: note, SourceIDs: []string{v.Instance.Source},
		})
	}
	e.Violet = nil
	for _, v := range moves {
		// The violet layer of a Prismatic Wall names no destination: which plane it is,
		// the GM says when it matters.
		if v.Destination == uuid.Nil {
			if err := exile(ctx, r.tx, r.campaignID, v.Target, e); err != nil {
				return err
			}
			continue
		}
		ok, err := game.VioletDestination(ctx, r.tx, r.campaignID, v.Origin, v.Destination, true)
		if err != nil {
			return err
		}
		if !ok {
			return ErrActionRefresh
		}
		var moved int
		err = r.tx.QueryRow(ctx, `WITH npc AS (UPDATE npcs SET location_id=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND location_id=$4 AND alive RETURNING id),
		pc AS (UPDATE player_characters SET current_location_id=$1,stats=stats-'srd521_story_here',updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND current_location_id=$4 RETURNING id)
		SELECT (SELECT count(*) FROM npc)+(SELECT count(*) FROM pc)`, v.Destination, v.Target, r.campaignID, v.Origin).Scan(&moved)
		if err != nil {
			return err
		}
		if moved != 1 {
			return ErrActionRefresh
		}
		e.DepartPlane(v.Target)
	}
	return nil
}
