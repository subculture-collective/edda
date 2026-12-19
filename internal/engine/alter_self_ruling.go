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

func (e *Engine) SetAlterSelfAppearanceRuling(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.AlterSelfAppearanceRuling) error {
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
	if pc.Status != "active" || pc.HP <= 0 || !r.Valid() {
		return RulingRefusal{Reason: "Alter Self appearance must state a cosmetic description with unchanged size and basic shape."}
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if err != nil || !srd521.IsSpellCohortFixture(sheet) || json.Unmarshal(pc.Stats, &env) != nil || !srd521.CohortEntitledAt(&env.Build, srd521.CasterClassLevel(sheet), srd521.AlterSelfSpell) {
		return ErrRulingNotFound
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.AlterSelfAppearanceRulingKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
