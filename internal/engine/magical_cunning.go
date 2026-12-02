package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveMagicalCunning finishes Magical Cunning's rite on the locked row: it
// restores the Pact Magic slots and spends the use together. The locked row,
// not the preview's sheet, decides what the rite restores.
func resolveMagicalCunning(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter) (*srd521.MagicalCunningReceipt, error) {
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)).Scan(&stats); err != nil {
		return nil, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil || envelope.Build.Features == nil {
		return nil, ErrActionRefresh
	}
	current, err := srd521.Project(stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, ErrActionRefresh
	}
	receipt, err := srd521.UseMagicalCunning(&envelope.Build, current)
	if err != nil {
		return nil, ErrActionRefresh
	}
	features, err := json.Marshal(envelope.Build.Features)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID), features); err != nil {
		return nil, err
	}
	return receipt, nil
}
