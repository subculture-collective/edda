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

// resolveRage enters or extends the player's Rage in the active encounter,
// whose Bonus Action the caller already spent. Entering saves one spent use.
func resolveRage(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, actionID uuid.UUID) (*srd521.RageReceipt, error) {
	if encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	if r := encounter.PlayerRage(); r != nil {
		receipt, err := srd521.ExtendRage(r, sheet, encounter.Round)
		if err != nil {
			return nil, ErrActionRefresh
		}
		return receipt, nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	state, receipt, err := srd521.EnterRage(&envelope.Build, sheet, actionID.String(), encounter.Round)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,rage_spent}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, envelope.Build.Features.RageSpent, pc.ID, campaignID); err != nil {
		return nil, err
	}
	encounter.StartRage(state)
	return receipt, nil
}
