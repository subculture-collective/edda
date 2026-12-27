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

func (e *Engine) SetContactRuling(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.ContactRuling) error {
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
	if pc.Status != "active" {
		return ErrRulingNotFound
	}
	if err := mayRule(ctx, tx, pc, srd521.ContactOtherPlaneSpell); err != nil {
		return err
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return err
	}
	if r.Validate() != nil || (r.PatronID != nil && srd521.WarlockLevel(sheet) < srd521.ContactPatronLevel) {
		return RulingRefusal{Reason: "Invalid Contact Other Plane ruling."}
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.ContactRulingKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
