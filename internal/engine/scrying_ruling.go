package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) SetScryingRuling(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.ScryingRuling) error {
	if owner == uuid.Nil || actor == uuid.Nil {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if pc.CurrentLocationID == nil || pc.Status != "active" {
		return ErrRulingNotFound
	}
	if err := mayRule(ctx, tx, pc, srd521.ScryingSpell); err != nil {
		return err
	}
	if r.Validate(*pc.CurrentLocationID) != nil {
		return RulingRefusal{Reason: "Invalid Scrying subject facts."}
	}
	subject, err := game.ReadScryingTarget(ctx, tx, campaign, r.Target, r.TargetLocation, true)
	if err != nil {
		return err
	}
	if subject == nil {
		return ErrRulingNotFound
	}
	if r.ConnectionItem != uuid.Nil {
		var exists bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity=1 AND id=$3)", campaign, actor, r.ConnectionItem).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrRulingNotFound
		}
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.ScryingRulingKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
