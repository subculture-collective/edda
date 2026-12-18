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

func (e *Engine) SetSurfaceThought(ctx context.Context, campaign, owner, actor uuid.UUID, r game.SurfaceThoughtRuling) error {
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
	if json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.CohortEntitledAt(&envelope.Build, srd521.CasterClassLevel(sheet), srd521.DetectThoughtsSpell) {
		return ErrRulingNotFound
	}
	if !r.Valid() {
		return RulingRefusal{Reason: "Invalid surface thought ruling."}
	}
	var valid bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM npcs WHERE id=$1 AND campaign_id=$2 AND location_id=$3 AND alive AND hp>0)`, r.Target, campaign, *pc.CurrentLocationID).Scan(&valid); err != nil {
		return err
	}
	if !valid {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(game.SurfaceThought{SurfaceThoughtRuling: r, Scene: *pc.CurrentLocationID, At: now, Alias: uuid.New()})
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, game.SurfaceThoughtKey, raw); err != nil {
		return err
	}
	// The aware NPC may elect or withdraw its check before a later actual
	// turn, using the same GM-authorized target; this never performs it.
	attention := game.ReadThoughtAttention(pc.Stats)
	if c := envelope.Build.Casting; c != nil && c.Concentration != nil && c.Concentration.Spell == srd521.DetectThoughtsSpell && c.Concentration.ID == attention.Cast && c.Concentration.ExpiresAt > now && attention.Aware && attention.Target == r.Target && attention.Scene == *pc.CurrentLocationID && r.DeepText != "" {
		attention.TryArcana = r.AttemptArcana
		if err := storeThoughtAttention(ctx, tx, campaign, actor, attention); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
