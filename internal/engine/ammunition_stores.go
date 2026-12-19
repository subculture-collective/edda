package engine

import (
	"context"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmAmmoAction(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, a *game.StoredAction, dice srd521.Dice) (any, string, error) {
	if p := a.AmmoStore; p != nil {
		var tag interface{ RowsAffected() int64 }
		var err error
		if p.Store != uuid.Nil {
			tag, err = tx.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,'{`+srd521.AmmoStoreKey+`}',to_jsonb($4::text)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3`, p.Ammo, campaign, actor, p.Store.String())
		} else {
			tag, err = tx.Exec(ctx, `UPDATE items SET properties=properties-'`+srd521.AmmoStoreKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3`, p.Ammo, campaign, actor)
		}
		if err != nil {
			return nil, "", err
		}
		if tag.RowsAffected() != 1 {
			return nil, "", ErrActionRefresh
		}
		text := "Ammunition removed from its store."
		if p.Store != uuid.Nil {
			text = "Ammunition placed in its store."
		}
		return &p.Receipt, text, nil
	}
	p := a.AmmoRecovery
	if p == nil {
		return nil, "", ErrActionRefresh
	}
	for _, r := range p.Rows {
		tag, err := tx.Exec(ctx, `UPDATE items SET quantity=quantity+$4,properties=properties-'`+game.ExpendedKey+`'-'`+srd521.AmmoEncounterKey+`'-'`+srd521.AmmoLocationKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$5 AND properties->>'`+srd521.AmmoEncounterKey+`'=$6 AND (properties->>'`+game.ExpendedKey+`')::int=$7`, r.ID, campaign, actor, r.Recovered, r.Before, p.Receipt.EncounterID, r.Spent)
		if err != nil {
			return nil, "", err
		}
		if tag.RowsAffected() != 1 {
			return nil, "", ErrActionRefresh
		}
	}
	if err := saveSpellClock(ctx, tx, campaign, p.Receipt.TimeAfter); err != nil {
		return nil, "", err
	}
	recharges, err := rechargeAtDawn(ctx, tx, campaign, p.Receipt.TimeBefore, p.Receipt.TimeAfter, dice)
	if err != nil {
		return nil, "", err
	}
	p.Receipt.Recharges = recharges
	return &p.Receipt, "You spend one minute searching the battlefield for your spent ammunition.", nil
}
func (e *Engine) PreviewAmmoAction(ctx context.Context, campaign uuid.UUID, entry string, recover bool) (*game.ActionPreview, error) {
	kind := srd521.AmmoStoreAction
	if recover {
		kind = srd521.AmmoRecoverAction
	}
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: kind, EntryID: entry})
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, fmt.Errorf("unavailable ammunition action")
	}
	return a.Preview, nil
}
