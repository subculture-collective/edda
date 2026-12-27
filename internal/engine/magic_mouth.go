package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmMagicMouth(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, first game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt) error {
	if plan.Choice == srd521.MagicMouthTrigger {
		return confirmMagicMouthTrigger(ctx, tx, campaign, pc, plan, first, r)
	}
	p := plan.MagicMouth
	if p == nil || first.Kind != "item" || first.ID != p.Declaration.Object || plan.Material == nil || plan.Material.ID == first.ID {
		return ErrActionRefresh
	}
	mark := srd521.MagicMouthMark{CastID: request.ActionID, Caster: pc.ID, StartedAt: r.TimeAfter, Declaration: p.Declaration}
	if !mark.Valid() {
		return ErrActionRefresh
	}
	raw, err := json.Marshal(append(slices.Clone(p.Marks), mark))
	if err != nil {
		return err
	}
	if err = consumeMaterial(ctx, tx, campaign, pc.ID, plan.Material); err != nil {
		return err
	}
	if err = guarded(ctx, tx, "UPDATE items SET properties=jsonb_set(properties,ARRAY[$4::text],$5::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1", first.ID, campaign, pc.ID, srd521.MagicMouthItemKey, raw); err != nil {
		return err
	}
	r.MagicMouth = &mark
	r.Results = append(r.Results, srd521.CohortResult{Target: first.Name, Outcome: fmt.Sprintf("Your message (%d seconds) is implanted until dispelled: %s. Your %s trigger: %s. Repeat: %t. Jade dust is consumed. Playback requires an authorized observation of the trigger.", p.Declaration.DeliverySeconds, p.Declaration.Message, p.Declaration.TriggerSense, p.Declaration.Trigger, *p.Declaration.Repeat)})
	return nil
}
