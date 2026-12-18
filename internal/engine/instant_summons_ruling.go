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

func (e *Engine) SetInstantSummonsRuling(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.SummonsTouchRuling) error {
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
	if json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.CohortEntitledAt(&envelope.Build, srd521.CasterClassLevel(sheet), srd521.InstantSummonsSpell) {
		return ErrRulingNotFound
	}
	if r.Validate(*pc.CurrentLocationID) != nil {
		return RulingRefusal{Reason: "Invalid Instant Summons touch ruling."}
	}
	touches := append([]srd521.IdentifyTouch{}, r.Sapphires...)
	for _, o := range r.Objects {
		touches = append(touches, o.Touch)
	}
	for _, touch := range touches {
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity=1 AND id=$3)`, campaign, actor, touch.ItemID).Scan(&exists); err != nil {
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
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.InstantSummonsRulingKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
