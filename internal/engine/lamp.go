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
	if p.Hold != "" {
		tag, err := tx.Exec(ctx, `UPDATE items SET equipped=$4,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND equipped=$5 AND quantity=1`, p.Lamp, campaign, actor, p.Hold == "hold", p.Equipped)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		r.Item = "Torch"
		r.SourceIDs = []string{srd521.EquipmentIdentityForSlug("torch")}
		r.Action = "interaction"
		r.Reason = "Torch held state changed; source fuel unchanged."
		return r, nil
	}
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
	if err := setItemProperties(ctx, tx, campaign, actor, p.Lamp, map[string]any{srd521.LampFuelKey: p.After}); err != nil {
		return nil, err
	}
	r.Item = map[string]string{"lamp": "Lamp", "hooded-lantern": "Hooded Lantern", "bullseye-lantern": "Bullseye Lantern", "candle": "Candle", "torch": "Torch"}[p.Slug]
	r.Lamp = &srd521.LampReceipt{Before: p.Before, After: p.After, OilFlaskUsed: p.Oil != uuid.Nil}
	r.SourceIDs = []string{srd521.EquipmentIdentityForSlug(p.Slug)}
	if p.Slug == "lamp" || p.Slug == "hooded-lantern" || p.Slug == "bullseye-lantern" {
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
		r.Reason = fmt.Sprintf("The %s is extinguished (Utilize action); unused fuel is retained.", r.Item)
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

func (e *Engine) PreviewTorchHold(ctx context.Context, campaign, id uuid.UUID, hold bool) (*game.ActionPreview, error) {
	mode := "stow"
	if hold {
		mode = "hold"
	}
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: fmt.Sprintf("%s:lamp-%s", id, mode)})
	if err != nil {
		return nil, err
	}
	return a.Preview, nil
}
