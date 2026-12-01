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

// resolveWholeness heals the Monk with Wholeness of Body in the active
// encounter, whose Bonus Action the caller already spent, and saves the
// spent use and the new HP.
func resolveWholeness(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, dice srd521.Dice) (*srd521.WholenessReceipt, error) {
	if encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	r, err := srd521.ResolveWholeness(&envelope.Build, sheet, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,stats=jsonb_set(stats,'{srd521,monk,wholeness_spent}',to_jsonb($2::int)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, r.HPAfter, envelope.Build.Monk.WholenessSpent, db.ToPgUUID(pc.ID), db.ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	encounter.SetHP(pc.ID, r.HPAfter)
	return r, nil
}
