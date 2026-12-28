package engine

import (
	"context"
	"fmt"
	"strings"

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

// writePages uses up the sheets and counts the pages against the open bottle of ink. The
// yield of about 500 pages is an estimate, so the last batch may run a little over it.
func writePages(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, plan *game.ItemPlan, r *srd521.ItemReceipt) (*srd521.ItemReceipt, error) {
	w := plan.Writing
	used, bottles := w.Used+w.Pages, w.Bottles
	if used >= game.InkPages {
		used, bottles = 0, bottles-1
	}
	statement, inkArgs := `UPDATE items SET quantity=$5,properties=jsonb_set(properties,'{srd521_ink_pages}',to_jsonb($6::bigint)),updated_at=clock_timestamp()`, []any{w.Ink, campaign, actor, w.Bottles, bottles, used}
	if bottles == 0 {
		statement, inkArgs = `DELETE FROM items`, inkArgs[:4]
	}
	tag, err := tx.Exec(ctx, statement+` WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4`, inkArgs...)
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
	r.Item, r.Action = strings.ToUpper(w.Paper[:1])+w.Paper[1:], "write"
	r.SourceIDs = w.Sources()
	r.Reason = fmt.Sprintf("Used %s and an Ink Pen for about %d handwritten words. Ink usage now totals %d pages.", w.SheetCount(), 250*w.Pages, w.Used+w.Pages)
	if used == 0 {
		r.Reason += " That bottle of ink is empty."
	}
	return r, nil
}
