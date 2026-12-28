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

func confirmBackpack(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, prepared *game.StoredAction) (*srd521.BackpackReceipt, error) {
	p := prepared.Backpack
	if p == nil {
		return nil, ErrActionRefresh
	}
	if p.Rift != nil {
		where, err := confirmRift(ctx, tx, campaign, actor, p.Rift)
		if err != nil {
			return nil, err
		}
		p.Receipt.Reason += where
		return &p.Receipt, nil
	}
	ids := p.Contents
	if ids == nil {
		ids = []uuid.UUID{}
	}
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, err
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,'{srd521_backpack_contents}',$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 AND properties=$5::jsonb`, p.BagID, campaign, actor, raw, p.Properties)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	return &p.Receipt, nil
}
func (e *Engine) DeclareBackpackVolume(ctx context.Context, campaign, owner, actor, item uuid.UUID, milliCuFt int64) error {
	if actor == uuid.Nil || item == uuid.Nil || milliCuFt <= 0 || milliCuFt > 1000000 {
		return RulingRefusal{Reason: "Declare a positive actual unit occupied volume, in thousandths of a cubic foot."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if c.RulesVersion != "srd-5.2.1" || c.Status != "active" || pc.Status != "active" || pc.HP <= 0 {
		return ErrRulingNotFound
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if activeEncounter(enc) {
		return RulingRefusal{Reason: "Declare measured volume outside an encounter.", Conflict: true}
	}
	reason, err := game.BackpackMeasureReason(ctx, tx, campaign, actor, item)
	if err != nil {
		return err
	}
	if reason != "" {
		return RulingRefusal{Reason: reason, Conflict: true}
	}
	// Compare the saved unit volume under the same locks and integer
	// normalization used by the Backpack read. An unchanged observation
	// must not invalidate a prepared pack or add a second history entry.
	var unchanged bool
	err = tx.QueryRow(ctx, `SELECT COALESCE((stats->'srd521_backpack_volumes'->>$1::text)::bigint = $4::bigint, false)
		FROM player_characters WHERE id=$3 AND campaign_id=$2`, item.String(), campaign, actor, milliCuFt).Scan(&unchanged)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if unchanged {
		return nil
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_backpack_volumes}',COALESCE(stats->'srd521_backpack_volumes','{}'::jsonb)||jsonb_build_object($1::text,$4::bigint)),updated_at=clock_timestamp() WHERE id=$3 AND campaign_id=$2`, item.String(), campaign, actor, milliCuFt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	return recordRuling(ctx, tx, campaign, "gm_backpack_volume", struct{}{}, "GM ruling: an owned item has a measured occupied volume.")
}
