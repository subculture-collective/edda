package engine

import (
	"context"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type missileWandReceipt struct {
	ItemID uuid.UUID                 `json:"item_id"`
	Spend  srd521.MissileExpenditure `json:"expenditure"`
	Cast   srd521.CohortCastReceipt  `json:"cast"`
	Reason string                    `json:"reason"`
}

func confirmMissileWand(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, a *game.StoredAction, sheet *srd521.CharacterSheet, targets []game.CohortTarget, encounter *combat.Encounter, req PreparedAction, dice srd521.Dice) (*missileWandReceipt, error) {
	item := a.Item
	spend, err := srd521.SpendMissileWand(sheet, item.Record.ItemFacts, item.MissileLevel, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if spend.Charge.Spent > 0 {
		if err := setItemProperties(ctx, tx, campaign, pc.ID, item.ItemID, map[string]any{srd521.ItemChargesKey: spend.Remaining}); err != nil {
			return nil, err
		}
	}
	r := &missileWandReceipt{ItemID: item.ItemID, Spend: spend, Cast: srd521.CohortCastReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.ItemUse, Spell: srd521.MagicMissileSpell, Label: "Magic Missile", SlotLevel: item.MissileLevel, TimeBefore: a.Clock, TimeAfter: a.Clock, SourceIDs: a.Preview.SourceIDs}}
	if err := confirmMissiles(ctx, tx, campaign, pc, targets, encounter, req, &r.Cast, dice); err != nil {
		return nil, err
	}
	r.Reason = fmt.Sprintf("Cast Magic Missile from the wand. %d darts hit.", len(targets))
	for _, hit := range r.Cast.Results {
		r.Reason += " " + hit.Target + " is hit."
	}
	if spend.Destroyed() {
		tag, err := tx.Exec(ctx, `DELETE FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1`, item.ItemID, campaign, pc.ID)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		r.Reason += " The wand crumbles into ashes."
	}
	return r, nil
}
