package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmLamp(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, p *game.LampPlan, r *srd521.ItemReceipt) (*srd521.ItemReceipt, error) {
	if p.Oil != uuid.Nil {
		var tag interface{ RowsAffected() int64 }
		var err error
		if p.OilQuantity == 1 {
			tag, err = tx.Exec(ctx, `DELETE FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1`, p.Oil, campaign, actor)
		} else {
			tag, err = tx.Exec(ctx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4`, p.Oil, campaign, actor, p.OilQuantity)
		}
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
	}
	lit := p.Lamp
	if p.Stack > 0 {
		// One Candle or Torch comes off the stack, and the others stay unlit.
		tag, err := tx.Exec(ctx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4`, p.Lamp, campaign, actor, p.Stack)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		if err := tx.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,description,item_type,rarity,properties,equipped,quantity) SELECT campaign_id,player_character_id,name,description,item_type,rarity,properties,false,1 FROM items WHERE id=$1 RETURNING id`, p.Lamp).Scan(&lit); err != nil {
			return nil, err
		}
	}
	if err := setItemProperties(ctx, tx, campaign, actor, lit, map[string]any{srd521.LampFuelKey: p.After}); err != nil {
		return nil, err
	}
	if p.Slug == srd521.Torch {
		// A burning Torch is also a Simple Melee weapon (p. 100).
		kind := "misc"
		if p.Ignite {
			kind = "weapon"
		}
		if _, err := tx.Exec(ctx, `UPDATE items SET item_type=$1::text,equipped=equipped AND $1::text='weapon' WHERE id=$2 AND campaign_id=$3`, kind, lit, campaign); err != nil {
			return nil, err
		}
	}
	r.Item = map[string]string{"lamp": "Lamp", srd521.HoodedLantern: "Hooded Lantern", srd521.BullseyeLantern: "Bullseye Lantern", "candle": "Candle", srd521.Torch: "Torch"}[p.Slug]
	r.Lamp = &srd521.LampReceipt{Before: p.Before, After: p.After, OilFlaskUsed: p.Oil != uuid.Nil}
	r.SourceIDs = []string{srd521.EquipmentIdentityForSlug(p.Slug)}
	if p.Slug == "lamp" || p.Slug == srd521.HoodedLantern || p.Slug == srd521.BullseyeLantern {
		r.SourceIDs = append(r.SourceIDs, srd521.EquipmentIdentityForSlug("oil"))
	}
	if p.Hood != "" {
		r.Action = "bonus"
		r.Reason = fmt.Sprintf("The Hooded Lantern hood is %sd (Bonus Action); fuel unchanged.", p.Hood)
		if p.Hood == "lower" {
			r.Reason = "The Hooded Lantern hood is lowered (Bonus Action); fuel unchanged."
		}
	} else if p.Ignite {
		r.Action = "bonus"
		r.SourceIDs = append(r.SourceIDs, srd521.EquipmentIdentityForSlug("tinderbox"))
		r.Reason = fmt.Sprintf("The %s is lit with the Tinderbox (Bonus Action).", r.Item)
	} else {
		r.Action = "utilize"
		r.Reason = fmt.Sprintf("The %s is out (Utilize action). It keeps the time it has left.", r.Item)
	}
	return r, nil
}
func (e *Engine) PreviewLamp(ctx context.Context, campaign, id uuid.UUID, ignite bool) (*game.ActionPreview, error) {
	mode := "extinguish"
	if ignite {
		mode = "ignite"
	}
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: fmt.Sprintf("%s:lamp-%s", id, mode)})
	if err != nil {
		return nil, err
	}
	return a.Preview, nil
}

func (e *Engine) PreviewLanternHood(ctx context.Context, campaign, id uuid.UUID, lower bool) (*game.ActionPreview, error) {
	mode := "raise"
	if lower {
		mode = "lower"
	}
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: fmt.Sprintf("%s:lamp-%s", id, mode)})
	if err != nil {
		return nil, err
	}
	return a.Preview, nil
}
