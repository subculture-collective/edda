package engine

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// spendBurst records one Burst of Ingenuity use on the familiar.
func spendBurst(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, plan *game.BurstPlan) error {
	if plan == nil {
		return ErrActionRefresh
	}
	record, err := srd521.SpendBurst(plan.Outstanding, plan.Now)
	if err != nil {
		return ErrActionRefresh
	}
	tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$1::text],$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, srd521.BurstKey, record, plan.Familiar, campaignID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return nil
}
