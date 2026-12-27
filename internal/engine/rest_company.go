package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// restCompany gives the creatures that slept beside a character their Hit
// Points back when its Long Rest completes, and ends what lowered their Hit
// Point maximum. The note names the ones the character knows, without numbers.
func restCompany(ctx context.Context, tx pgx.Tx, campaign, character uuid.UUID, effect *srd521.EffectReceipt) error {
	if effect == nil || effect.Recharge == nil || effect.Recharge.Event != srd521.LongRestCompleted {
		return nil
	}
	company, err := game.RestingCompany(ctx, tx, campaign, character)
	if err != nil {
		return err
	}
	for _, c := range company {
		if err := guarded(ctx, tx, `UPDATE npcs SET hp=$3,properties=COALESCE(properties,'{}'::jsonb)-'`+srd521.HPMaxReductionsKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive`, c.ID, campaign, c.MaxHP); err != nil {
			return err
		}
	}
	effect.Reason += game.RestNote(company)
	return nil
}
