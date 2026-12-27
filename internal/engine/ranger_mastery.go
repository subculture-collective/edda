package engine

import (
	"context"
	"encoding/json"
	"slices"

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
	change, err := srd521.ChangeMastery(pc.Stats, sheet, choiceKind, option, replacement)
	if err != nil {
		return weaponMasteryChange{}, ErrActionRefresh
	}
	saved := weaponMasteryChange{change.Before, change.After, change.Source}
	raw, err := json.Marshal(change.After)
	if err != nil {
		return weaponMasteryChange{}, err
	}
	// A class taken later, other than a Fighter or a Barbarian, keeps its kinds
	// beside its level.
	if i := slices.IndexFunc(sheet.Classes, func(c srd521.SheetClass) bool { return c.Class == change.Class }); i > 0 && change.Class != "fighter" && change.Class != "barbarian" {
		return saved, guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','classes',$4::int::text,'masteries'],$3::jsonb),updated_at=clock_timestamp()
			WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, raw, i)
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=CASE
		WHEN $4 IN ('','fighter') AND jsonb_typeof(stats#>'{srd521,features,fighter_choices}') = 'object' THEN
			jsonb_set(CASE WHEN $3::jsonb ? (stats#>>'{srd521,features,fighter_choices,next_mastery}')
				THEN stats #- '{srd521,features,fighter_choices,next_mastery}' ELSE stats END,
				'{srd521,features,fighter_choices,masteries}', $3::jsonb)
		WHEN $4 IN ('','barbarian') AND jsonb_typeof(stats#>'{srd521,features,barbarian_choices}') = 'object' THEN
			jsonb_set(stats,'{srd521,features,barbarian_choices,masteries}', $3::jsonb)
		ELSE jsonb_set(stats,'{srd521_creation}',COALESCE(NULLIF(stats->'srd521_creation','null'::jsonb),'{}'::jsonb)
			|| jsonb_build_object('weapon_mastery',$3::jsonb))
		END, updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, raw, change.Class); err != nil {
		return weaponMasteryChange{}, err
	}
	return saved, nil
}
