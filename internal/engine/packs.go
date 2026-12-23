package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) PreviewPack(ctx context.Context, campaign, id uuid.UUID) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + ":unpack"})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// PreviewItemUse prepares one owned item's ordinary use, including a Ring of
// Jumping. Item-specific eligibility remains in the shared action path.
func (e *Engine) PreviewItemUse(ctx context.Context, campaign, id uuid.UUID) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String()})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// PreviewAttune prepares attuning to an owned magic item, or ending the
// attunement, over a Short Rest.
func (e *Engine) PreviewAttune(ctx context.Context, campaign, id uuid.UUID, end bool) (*game.ActionPreview, error) {
	kind := srd521.ItemAttune
	if end {
		kind = srd521.ItemUnattune
	}
	prepared, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: kind, EntryID: id.String()})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// PreviewPotion prepares drinking an owned Potion of Healing or giving it to
// one of the preview's targets.
func (e *Engine) PreviewPotion(ctx context.Context, campaign, id uuid.UUID) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ConsumableUse, EntryID: id.String()})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

func unpackEquipment(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, plan *game.ItemPlan, request PreparedAction, r *srd521.ItemReceipt) (*srd521.ItemReceipt, error) {
	p := plan.Pack
	if request.Intent.Kind != srd521.ItemUse || request.Intent.EntryID != plan.ItemID.String()+":unpack" || plan.Quantity < 1 {
		return nil, ErrActionRefresh
	}
	query := `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp()`
	if plan.Quantity == 1 {
		query = "DELETE FROM items"
	}
	tag, err := tx.Exec(ctx, query+` WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND NOT equipped`, plan.ItemID, campaign, actor, plan.Quantity)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	for _, child := range p.Contents {
		properties, err := json.Marshal(map[string]any{"srd521_id": child.Item, "srd521_acquisition": map[string]any{"kind": "unpack", "receipt": request.ActionID, "unit": child.Unit}})
		if err != nil {
			return nil, err
		}
		var id uuid.UUID
		if err = tx.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,equipped,quantity) VALUES($1,$2,$3,'misc','common',$4,false,$5) RETURNING id`, campaign, actor, child.Name, properties, child.Quantity).Scan(&id); err != nil {
			return nil, err
		}
		if child.Item == "waterskin" && child.Unit == "item" && child.Quantity == 1 {
			r.WaterskinStack = &srd521.UnpackedRationStack{ItemID: id.String(), OwnerID: actor.String(), Quantity: 1}
		}
		if child.Item == "rations" && child.Unit == "day" {
			r.RationStack = &srd521.UnpackedRationStack{ItemID: id.String(), OwnerID: actor.String(), Quantity: child.Quantity}
		}
	}
	r.Item, r.Action, r.Unpacked = p.Name, "unpack", p
	r.SourceIDs = []string{p.Identity}
	r.Reason = fmt.Sprintf("Unpacked %s into your inventory: %s.", p.Name, p.Summary())
	return r, nil
}

func (e *Engine) PreviewTool(ctx context.Context, campaign, id uuid.UUID, index int) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: fmt.Sprintf("%s:utilize-%d", id, index)})
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}
