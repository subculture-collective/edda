package engine

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// confirmRangerChoice saves a Ranger spell replacement the locked row still
// allows.
func confirmRangerChoice(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, receipt *srd521.CreationChoiceReceipt) (*srd521.CreationChoiceReceipt, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, ErrActionRefresh
	}
	again, next, err := srd521.ResolveRangerChoice(&envelope.Build, sheet, receipt.Choice)
	if err != nil || again.Reason != receipt.Reason {
		return nil, ErrActionRefresh
	}
	cohort := next.Casting.SpellCohort
	spells, err := json.Marshal(cohort.Spells)
	if err != nil {
		return nil, err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,casting,spell_cohort,spells}',$1::jsonb),'{srd521,casting,spell_cohort,prepared_rest}',to_jsonb($2::int)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, spells, *cohort.PreparedRest, pc.ID, campaignID); err != nil {
		return nil, err
	}
	return again, nil
}

// saveAdmissionMastery records a level 1 Barbarian's, Paladin's, Ranger's or
// Rogue's Weapon Mastery kinds where the attack rules and the Long Rest replacement read
// them, and returns the saved stats.
func saveAdmissionMastery(ctx context.Context, tx pgx.Tx, campaignID, characterID uuid.UUID, masteries []string) ([]byte, error) {
	raw, err := json.Marshal(masteries)
	if err != nil {
		return nil, err
	}
	var updated []byte
	err = tx.QueryRow(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_creation}',COALESCE(NULLIF(stats->'srd521_creation','null'::jsonb),'{}'::jsonb)
		|| jsonb_build_object('weapon_mastery',$3::jsonb)) WHERE id=$1 AND campaign_id=$2 RETURNING stats`, characterID, campaignID, raw).Scan(&updated)
	return updated, err
}
