package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) PreviewGoodberry(ctx context.Context, campaign, id uuid.UUID, give bool) (*game.ActionPreview, error) {
	suffix := ":eat"
	if give {
		suffix = ":give"
	}
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String() + suffix})
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}
func confirmGoodberry(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, request PreparedAction) (*srd521.ItemReceipt, error) {
	b := prepared.Item.Goodberry
	now := prepared.Clock
	r := &srd521.ItemReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.ItemUse, Item: "Goodberry", ItemID: b.Item.String(), TimeBefore: now, TimeAfter: now, SourceIDs: []string{srd521.SourceID(srd521.GoodberrySpell)}, Goodberry: &srd521.GoodberryReceipt{}}
	if b.Give {
		if request.TargetID == uuid.Nil || request.TargetID == pc.ID || pc.CurrentLocationID == nil {
			return nil, ErrActionRefresh
		}
		var target uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM player_characters WHERE id=$1 AND campaign_id=$2 AND user_id=$3 AND status='active' AND current_location_id=$4 AND hp>0 FOR UPDATE`, request.TargetID, campaign, pc.UserID, *pc.CurrentLocationID).Scan(&target); err != nil {
			return nil, ErrActionRefresh
		}
		tag, err := tx.Exec(ctx, `UPDATE srd521_goodberry_sources SET holder_id=$1 WHERE item_id=$2 AND campaign_id=$3 AND holder_id=$4 AND consumed_at IS NULL AND created_at<=$5 AND expires_at>$5`, target, b.Item, campaign, pc.ID, now)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		tag, err = tx.Exec(ctx, `UPDATE items SET player_character_id=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND player_character_id=$4 AND quantity=1 AND NOT equipped AND properties=$5::jsonb`, target, b.Item, campaign, pc.ID, b.Properties)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		r.Action = "hand-over"
		r.Goodberry.Transferred = true
		r.Reason = "Handed over one actual Goodberry; its original expiry is unchanged."
		return r, nil
	}
	if request.TargetID != uuid.Nil {
		return nil, ErrActionRefresh
	}
	tag, err := tx.Exec(ctx, `UPDATE srd521_goodberry_sources SET consumed_at=$1,consume_action=$2 WHERE item_id=$3 AND campaign_id=$4 AND holder_id=$5 AND consumed_at IS NULL AND created_at<=$1 AND expires_at>$1`, now, request.ActionID, b.Item, campaign, pc.ID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	tag, err = tx.Exec(ctx, `DELETE FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 AND NOT equipped AND properties=$4::jsonb`, b.Item, campaign, pc.ID, b.Properties)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	// This fixed source heals exactly one actual HP, not a spellcasting modifier.
	hp, regained := min(pc.MaxHP, pc.HP+1), ""
	if reason := srd521.NoHealing(pc.Stats); reason != "" {
		hp, regained = pc.HP, " "+reason
	}
	tag, err = tx.Exec(ctx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND hp=$4 AND max_hp=$5`, hp, pc.ID, campaign, pc.HP, pc.MaxHP)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	if prepared.Encounter != nil && prepared.Encounter.Status == "active" {
		prepared.Encounter.SetHP(pc.ID, hp)
	}
	r.Action = "bonus"
	r.Goodberry.HPBefore = pc.HP
	r.Goodberry.HPAfter = hp
	r.Goodberry.NourishedUntil = now + srd521.GoodberrySeconds
	r.Reason = fmt.Sprintf("Ate one Goodberry with a Bonus Action: regained %d HP and nourishment for 24 hours.%s", hp-pc.HP, regained)
	return r, nil
}
