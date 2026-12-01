package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveInnateSorcery activates the isolated Sorcerer's Innate Sorcery in the
// active encounter, whose Bonus Action the caller already spent. The spent use
// and the end second save together.
func resolveInnateSorcery(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, now int) (*srd521.InnateSorceryReceipt, error) {
	if encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	r, err := srd521.ActivateInnateSorcery(&envelope.Build, sheet, now)
	if err != nil {
		return nil, ErrActionRefresh
	}
	changed, err := json.Marshal(map[string]any{"innate_sorcery_spent": envelope.Build.Features.InnateSorcerySpent, "innate_sorcery_until": r.EndsAt, "sorcery_points_spent": envelope.Build.Features.SorceryPointsSpent})
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',(stats->'srd521'->'features')||$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, changed, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	return r, nil
}
