package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type weaponMasteryChange struct {
	Before []string `json:"before"`
	After  []string `json:"after"`
	Source string   `json:"source"`
}

func saveWeaponMastery(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, choiceKind, option string, replacement bool) (weaponMasteryChange, error) {
	current, err := srd521.MasteryChoices(pc.Stats)
	if err != nil {
		return weaponMasteryChange{}, ErrActionRefresh
	}
	next, source, err := srd521.SelectMastery(sheet, current, choiceKind, option, replacement)
	if err != nil {
		return weaponMasteryChange{}, ErrActionRefresh
	}
	raw, err := json.Marshal(next)
	if err != nil {
		return weaponMasteryChange{}, err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=CASE
		WHEN jsonb_typeof(stats#>'{srd521,features,fighter_choices}') = 'object' THEN
			jsonb_set(CASE WHEN $3::jsonb ? (stats#>>'{srd521,features,fighter_choices,next_mastery}')
				THEN stats #- '{srd521,features,fighter_choices,next_mastery}' ELSE stats END,
				'{srd521,features,fighter_choices,masteries}', $3::jsonb)
		WHEN jsonb_typeof(stats#>'{srd521,features,barbarian_choices}') = 'object' THEN
			jsonb_set(stats,'{srd521,features,barbarian_choices,masteries}', $3::jsonb)
		ELSE jsonb_set(stats,'{srd521_creation}',COALESCE(NULLIF(stats->'srd521_creation','null'::jsonb),'{}'::jsonb)
			|| jsonb_build_object('weapon_mastery',$3::jsonb))
		END, updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, raw); err != nil {
		return weaponMasteryChange{}, err
	}
	return weaponMasteryChange{current, next, source}, nil
}
