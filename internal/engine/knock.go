package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmKnock(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, item *game.ItemCast, target game.CohortTarget, r *srd521.CohortCastReceipt) error {
	if target.Kind != "object" || target.Object == nil || target.ID == uuid.Nil {
		return ErrActionRefresh
	}
	copy := *target.Object
	outcome, ok := game.ApplyKnock(&copy, r.TimeAfter)
	if !ok {
		return ErrActionRefresh
	}
	raw, err := json.Marshal(copy)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{srd521_object}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND properties->'srd521_object'=$4::jsonb`, raw, target.ID, campaign, target.Raw)
	if err != nil || tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	outcome += "."
	if !item.Charged() {
		// A Chime of Opening's note says what sound replaces this one.
		outcome += " A loud knock, audible up to 300 feet, emanates from the target."
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: outcome})
	return nil
}
