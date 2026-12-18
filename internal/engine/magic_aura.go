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

func (e *Engine) SetMagicAuraTouch(ctx context.Context, campaign, owner, actor uuid.UUID, r game.MagicAuraTouchInput) error {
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
	if json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.CohortEntitledAt(&envelope.Build, srd521.CasterClassLevel(sheet), srd521.MagicAuraSpell) {
		return ErrRulingNotFound
	}
	if !r.Valid() {
		return RulingRefusal{Reason: "Invalid Magic Aura touch ruling."}
	}
	var valid bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM npcs WHERE id=$1 AND campaign_id=$2 AND location_id=$3 AND (alive OR properties ? 'srd521_object')) OR EXISTS(SELECT 1 FROM player_characters WHERE id=$1 AND campaign_id=$2 AND current_location_id=$3 AND status='active' AND user_id=$4)`, r.Target, campaign, *pc.CurrentLocationID, owner).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(game.MagicAuraTouch{MagicAuraTouchInput: r, Scene: *pc.CurrentLocationID, At: now})
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, game.MagicAuraTouchKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
