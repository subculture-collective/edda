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

// resolveNaturesVeil uses the isolated Ranger's Nature's Veil in the active
// encounter, whose Bonus Action the caller already spent. The spent use saves
// with the character; the Veil itself lives in the encounter, which the caller
// saves with the action.
func resolveNaturesVeil(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter) (*srd521.NaturesVeilReceipt, error) {
	if encounter == nil || encounter.Status != "active" || encounter.VeilOf(pc.ID) != nil {
		return nil, ErrActionRefresh
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	state, r, err := srd521.UseNaturesVeil(&envelope.Build, sheet, encounter.Round)
	if err != nil {
		return nil, ErrActionRefresh
	}
	spent, err := json.Marshal(envelope.Build.Features.NaturesVeilSpent)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,natures_veil_spent}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, spent, pc.ID, campaignID); err != nil {
		return nil, err
	}
	encounter.StartVeil(state)
	return r, nil
}
