package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// bardBuild reads the acting Bard's stored build.
func bardBuild(pc domain.PlayerCharacter) (*srd521.Build, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	return &envelope.Build, nil
}

// resolveBardicInspiration gives the prepared recipient one die and spends one
// use. The recipient's held die and the Bard's spent count save together, and the
// recipient is read again under its row lock so a die it gained meanwhile is
// never overwritten.
func resolveBardicInspiration(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, targetID uuid.UUID) (*srd521.InspirationReceipt, error) {
	target := prepared.InspirationTarget(targetID)
	build, err := bardBuild(pc)
	if err != nil || target == nil {
		return nil, ErrActionRefresh
	}
	var stats []byte
	if err := tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 AND user_id=$3 AND status='active' AND hp>0 FOR UPDATE`, target.ID, campaignID, pc.UserID).Scan(&stats); err != nil {
		return nil, ErrActionRefresh
	}
	held, err := srd521.DecodeHeldInspiration(stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	receipt, die, err := srd521.GiveInspiration(build, sheet, pc.ID.String(), target.ID.String(), target.Name, held, prepared.Clock)
	if err != nil {
		return nil, ErrActionRefresh
	}
	encoded, err := json.Marshal(die)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.HeldInspirationKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, target.ID, campaignID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,inspiration_spent}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, build.Features.InspirationSpent, pc.ID, campaignID); err != nil {
		return nil, err
	}
	return receipt, nil
}

// resolveFontOfInspiration expends one slot and regains one use, saving both
// counters together.
func resolveFontOfInspiration(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, slotLevel int) (*srd521.FontReceipt, error) {
	build, err := bardBuild(pc)
	if err != nil {
		return nil, ErrActionRefresh
	}
	receipt, err := srd521.UseFontOfInspiration(build, sheet, slotLevel)
	if err != nil {
		return nil, ErrActionRefresh
	}
	slots, err := json.Marshal(build.Features.SlotsSpent)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,features,inspiration_spent}',to_jsonb($1::int)),'{srd521,features,slots_spent}',$2::jsonb),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$4`, build.Features.InspirationSpent, slots, pc.ID, campaignID); err != nil {
		return nil, err
	}
	return receipt, nil
}

// resolveSuperiorInspiration applies the Initiative recovery the encounter's
// start triggers. It returns nil for a character without the feature.
func resolveSuperiorInspiration(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet) (*srd521.SuperiorInspirationReceipt, error) {
	if !srd521.HasFeature(sheet, srd521.FeatureSuperiorInspiration) {
		return nil, nil
	}
	build, err := bardBuild(pc)
	if err != nil {
		return nil, ErrActionRefresh
	}
	receipt := srd521.SuperiorInspiration(build, sheet)
	if receipt == nil || receipt.Regained == 0 {
		return receipt, nil
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,inspiration_spent}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, build.Features.InspirationSpent, pc.ID, campaignID); err != nil {
		return nil, err
	}
	return receipt, nil
}
