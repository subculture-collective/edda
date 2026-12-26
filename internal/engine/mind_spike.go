package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// mindSpikes lets the caster track the creature that failed Mind Spike's save, for as long
// as this casting's Concentration lasts.
func mindSpikes(ctx context.Context, tx pgx.Tx, campaign, caster, target uuid.UUID, r *srd521.CohortCastReceipt) error {
	if r.After == nil || r.After.Spell != srd521.MindSpikeSpell {
		return ErrActionRefresh
	}
	r.After.RecipientIDs = []string{target.String()}
	return guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration,recipient_ids}',jsonb_build_array($4::text)),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3`, campaign, caster, r.After.ID, target.String())
}
