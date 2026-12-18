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

func (e *Engine) SetSeemingRuling(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.SeemingRuling) error {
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
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.IsSpellCohortFixture(sheet) {
		return ErrRulingNotFound
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.CohortEntitledAt(&envelope.Build, srd521.CasterClassLevel(sheet), srd521.SeemingSpell) {
		return ErrRulingNotFound
	}
	if !r.Valid() || r.Scene != *pc.CurrentLocationID {
		return RulingRefusal{Reason: "Invalid per-recipient witnessed appearance."}
	}
	c, _, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if err != nil {
		return err
	}
	targets, _, err := game.SeemingCandidates(ctx, tx, c, pc, r, 30, true)
	if err != nil {
		return err
	}
	if len(targets) != len(r.Recipients) {
		return RulingRefusal{Reason: "Every recipient needs an exact current visible in-range body and gear witness."}
	}

	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.SeemingRulingKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
