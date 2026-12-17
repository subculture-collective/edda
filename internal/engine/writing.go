package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) PreviewWriting(ctx context.Context, campaign, id uuid.UUID, pages int) (*game.ActionPreview, error) {
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: fmt.Sprintf("%s:write-%d", id, pages)})
	if err != nil {
		return nil, err
	}
	return a.Preview, nil
}

// The source gives an approximate yield, not a charge limit. Record pages
// against this bottle without deleting ink or charging money per word.
func writePages(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, plan *game.ItemPlan, r *srd521.ItemReceipt) (*srd521.ItemReceipt, error) {
	w := plan.Writing
	tag, err := tx.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,'{srd521_ink_pages}',to_jsonb($4::bigint)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1`, w.Ink, campaign, actor, w.Used+w.Pages)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	sql := "UPDATE items SET quantity=quantity-$5,updated_at=clock_timestamp()"
	args := []any{plan.ItemID, campaign, actor, plan.Quantity}
	if w.Pages == plan.Quantity {
		sql = "DELETE FROM items"
	} else {
		args = append(args, w.Pages)
	}
	tag, err = tx.Exec(ctx, sql+" WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4", args...)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	r.Item, r.Action = "Parchment", "write"
	r.SourceIDs = w.Sources()
	r.Reason = fmt.Sprintf("Used %s and an Ink Pen for about %d handwritten words. Ink usage now totals %d pages.", w.SheetCount(), 250*w.Pages, w.Used+w.Pages)
	return r, nil
}
