package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type rangerMasteryChange struct {
	Before []string `json:"before"`
	After  []string `json:"after"`
	Source string   `json:"source"`
}

func saveRangerMastery(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, option string, replacement bool) (rangerMasteryChange, error) {
	current, err := srd521.MasteryChoices(pc.Stats)
	if err != nil {
		return rangerMasteryChange{}, ErrActionRefresh
	}
	next, err := srd521.RangerMasterySelection(sheet, current, option, replacement)
	if err != nil {
		return rangerMasteryChange{}, ErrActionRefresh
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return rangerMasteryChange{}, err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_creation}',COALESCE(NULLIF(stats->'srd521_creation','null'::jsonb),'{}'::jsonb)||jsonb_build_object('weapon_mastery',$3::jsonb)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, raw); err != nil {
		return rangerMasteryChange{}, err
	}
	return rangerMasteryChange{current, next, srd521.RangerMasterySource}, nil
}
