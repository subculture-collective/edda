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

func (e *Engine) SetSilentImageRuling(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.MajorImageRuling) error {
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
	if err := mayRule(ctx, tx, pc, srd521.SilentImageSpell); err != nil {
		return err
	}
	if r.SpellID() != srd521.SilentImageSpell || r.Scene != *pc.CurrentLocationID || !game.ValidateMajorImageObservers(ctx, tx, campaign, owner, actor, r) {
		return RulingRefusal{Reason: "Invalid Silent Image ruling or observer."}
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.SilentImageRulingKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
