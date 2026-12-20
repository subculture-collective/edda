package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmDruidStaffPosition(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, p *game.DruidStaffPosition, now int) (*srd521.ItemReceipt, error) {
	updated, err := tx.Exec(ctx, `UPDATE items SET equipped=$4,updated_at=clock_timestamp()
 WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND equipped=$5
 AND item_type='weapon' AND rarity='common' AND quantity=1
 AND properties='{"srd521_id":"druidic-focus-quarterstaff"}'::jsonb`, p.ID, campaign, actor, p.After, p.Before)
	if err != nil {
		return nil, err
	}
	if updated.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	action, reason := "stow", "Druidic Focus quarterstaff stowed."
	if p.After {
		action, reason = "hold", "Druidic Focus quarterstaff held."
	}
	return &srd521.ItemReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.ItemUse, ItemID: p.ID.String(), Item: "Druidic Focus (Quarterstaff)", Action: action, Reason: reason, TimeBefore: now, TimeAfter: now, SourceIDs: []string{game.DruidStaffSource, game.DruidStaffInteractionSource}}, nil
}

func (e *Engine) PreviewDruidStaff(ctx context.Context, campaign, id uuid.UUID, hold bool) (*game.ActionPreview, error) {
	c, pc, err := e.actingSnapshot(ctx, campaign)
	if err != nil {
		return nil, err
	}
	suffix := game.DruidStaffStowSuffix
	if hold {
		suffix = game.DruidStaffHoldSuffix
	}
	p, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, game.ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: id.String() + suffix}, false)
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}
