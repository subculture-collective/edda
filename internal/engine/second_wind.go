package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveSecondWind heals the isolated Fighter in the active encounter, whose
// Bonus Action the caller already spent. The healing, the spent use and the
// encounter actor's Hit Points are saved together.
func resolveSecondWind(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, dice srd521.Dice) (*srd521.SecondWindReceipt, error) {
	if encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	receipt, err := srd521.UseSecondWind(&envelope.Build, sheet, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,stats=jsonb_set(stats,'{srd521,features,second_wind_spent}',to_jsonb($2::int)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, receipt.HPAfter, envelope.Build.Features.SecondWindSpent, pc.ID, campaignID); err != nil {
		return nil, err
	}
	encounter.SetHP(pc.ID, receipt.HPAfter)
	return receipt, nil
}
