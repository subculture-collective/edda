package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// wishLearning replaces a feat of the caster with another one. The casting has been saved
// already, so the row holds what it cost.
func wishLearning(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, encounter *combat.Encounter, r *srd521.CohortCastReceipt) error {
	if plan.Learning == nil {
		return ErrActionRefresh
	}
	if err := tx.QueryRow(ctx, `SELECT stats,level,hp,max_hp,experience FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, pc.ID, campaign).Scan(&pc.Stats, &pc.Level, &pc.HP, &pc.MaxHP, &pc.Experience); err != nil {
		return err
	}
	learned, err := game.LearnFeat(pc, plan.Learning.Swap, r.TimeAfter)
	if err != nil {
		return ErrActionRefresh
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=$3::jsonb,updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, learned.Stats); err != nil {
		return err
	}
	if err := moveHPMaximum(ctx, tx, campaign, pc.ID, encounter, learned.HP, learned.MaxHP); err != nil {
		return err
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: "Sudden Learning", Outcome: lowerFirst(learned.Text)})
	return nil
}
