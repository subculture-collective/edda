package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// useWornItem takes the Magic action of a Periapt of Health or a Pearl of Power:
// it spends the item until the next dawn and gives back the Hit Points or the
// spell slot.
func useWornItem(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, r *srd521.ItemReceipt, dice srd521.Dice) error {
	plan := prepared.Item
	item := plan.Record
	if srd521.WornUseReason(sheet, pc.Stats, item, prepared.Clock) != "" {
		return ErrActionRefresh
	}
	if err := setItemProperties(ctx, tx, campaignID, pc.ID, plan.ItemID, map[string]any{srd521.ItemChargesKey: *item.Charges - 1}); err != nil {
		return err
	}
	r.SourceIDs = []string{"srd-5.2.1:content/items/" + item.ID}
	if item.ID == srd521.PeriaptOfHealthID {
		healed, err := srd521.RollPeriaptHealing(sheet, dice)
		if err != nil {
			return err
		}
		result, err := healCaster(ctx, tx, campaignID, pc, healed.Total, prepared.Encounter, dice)
		if err != nil {
			return err
		}
		healed.HPBefore, healed.HPAfter = *result.HPBefore, *result.HPAfter
		r.Healed = healed
		r.Reason = fmt.Sprintf("%s uses the %s: 2d4 %v + %d = %d; %s %s. It can't be used again until the next dawn.", pc.Name, item.Name, healed.Dice, healed.Bonus, healed.Total, pc.Name, result.Outcome)
		return nil
	}
	level := srd521.PearlSlot(sheet)
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.RegainSlot(&envelope.Build, level) {
		return ErrActionRefresh
	}
	b, saved := &envelope.Build, map[string]any{}
	if b.Features != nil {
		saved["features"] = b.Features
	}
	if b.Casting != nil {
		saved["casting"] = b.Casting
	}
	fields, err := json.Marshal(saved)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521}',(stats->'srd521')||$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, fields, pc.ID, campaignID)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrActionRefresh
	}
	r.SlotRegained = level
	r.Reason = fmt.Sprintf("%s uses the %s and regains an expended level %d spell slot. It can't be used again until the next dawn.", pc.Name, item.Name, level)
	return err
}
