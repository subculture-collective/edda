package engine

import (
	"context"
	"encoding/json"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmMageHand persists a cast or later control of a Mage Hand after the
// generic cohort confirmation has revalidated the spellcasting fixture.
func confirmMageHand(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, req PreparedAction, r *srd521.CohortCastReceipt) error {
	plan := p.MageHand
	if plan == nil || req.TargetID != pc.ID || r.Spell != srd521.MageHandSpell || r.SlotLevel != 0 ||
		plan.Ruling.Actor != pc.ID || pc.CurrentLocationID == nil || plan.Ruling.Location != *pc.CurrentLocationID || plan.Ruling.Validate() != nil {
		return ErrActionRefresh
	}
	control := r.Choice == srd521.MageHandControl
	if control != (plan.Mark != nil) || (!control && r.Choice != srd521.MageHandManifest && r.Choice != srd521.MageHandUse) {
		return ErrActionRefresh
	}
	mark := srd521.MageHandMark{Cast: req.ActionID, Caster: pc.ID, Location: *pc.CurrentLocationID, Start: r.TimeAfter, End: r.TimeAfter + srd521.MageHandSeconds, Distance: plan.Ruling.PointDistance, Clock: r.TimeAfter}
	if control {
		old := plan.Mark
		if old == nil || !old.Live(pc.ID, pc.CurrentLocationID, r.TimeBefore, old.Distance) {
			return ErrActionRefresh
		}
		mark = *old
		mark.Distance, mark.Clock = plan.Ruling.PointDistance, r.TimeAfter
		if plan.Encounter != nil && plan.Encounter.Status == "active" {
			if old.Encounter != plan.Encounter.ID || old.Round >= plan.Encounter.Round || plan.Encounter.Active().ID != pc.ID {
				return ErrActionRefresh
			}
			mark.Encounter, mark.Round = plan.Encounter.ID, plan.Encounter.Round
		} else if old.Clock >= r.TimeBefore {
			return ErrActionRefresh
		}
	} else if plan.Encounter != nil && plan.Encounter.Status == "active" {
		mark.Encounter, mark.Round = plan.Encounter.ID, plan.Encounter.Round
	}
	if !mark.Live(pc.ID, pc.CurrentLocationID, r.TimeAfter, mark.Distance) {
		return ErrActionRefresh
	}
	if err := confirmMageHandOperation(ctx, tx, campaign, pc, plan); err != nil {
		return err
	}
	raw, err := json.Marshal(mark)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, srd521.MageHandMarkKey, raw); err != nil {
		return err
	}
	receipt := &srd521.MageHandReceipt{Cast: mark.Cast, End: mark.End, Distance: mark.Distance, Operation: plan.Ruling.Operation, ObjectID: plan.ObjectID}
	r.MageHand = receipt
	if plan.Ruling.Operation == "" {
		outcome := "A spectral floating hand appears at the ruled point for up to one minute. It has no Concentration and vanishes if it is ever farther than 30 feet from you."
		if control {
			outcome = "Your spectral hand moves to the ruled point. It remains for its original one-minute duration."
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Mage Hand", Outcome: outcome})
	} else {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: plan.ObjectID.String(), Target: "Ruled object", Outcome: "Mage Hand completed the selected operation: " + strings.ReplaceAll(plan.Ruling.Operation, "-", " ") + "."})
	}
	return nil
}

func confirmMageHandOperation(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.MageHandPlan) error {
	if plan.Ruling.Operation == "" {
		return nil
	}
	if plan.ObjectID == uuid.Nil || len(plan.ObjectRaw) == 0 {
		return ErrActionRefresh
	}
	if plan.Ruling.Operation == game.MageHandOpenDoor {
		tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{srd521_door,state}','"open"'),updated_at=clock_timestamp()
WHERE id=$1 AND campaign_id=$2 AND location_id=$3 AND properties->'srd521_door'=$4::jsonb
  AND properties#>>'{srd521_door,state}'='closed' AND properties#>>'{srd521_door,locked}'='false'`, plan.ObjectID, campaign, *pc.CurrentLocationID, plan.ObjectRaw)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
		return nil
	}
	if plan.Object == nil {
		return ErrActionRefresh
	}
	path, value := "", ""
	switch plan.Ruling.Operation {
	case game.MageHandOpenContainer:
		path, value = "open", "true"
	case game.MageHandStow:
		path, value = "stored", "true"
	case game.MageHandRetrieve:
		path, value = "stored", "false"
	case game.MageHandPour:
		path, value = "poured", "true"
	default:
		return ErrActionRefresh
	}
	tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,ARRAY['srd521_mage_hand',$4::text],$5::jsonb),updated_at=clock_timestamp()
WHERE id=$1 AND campaign_id=$2 AND location_id=$3 AND properties->'srd521_mage_hand'=$6::jsonb`, plan.ObjectID, campaign, *pc.CurrentLocationID, path, value, plan.ObjectRaw)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return nil
}
