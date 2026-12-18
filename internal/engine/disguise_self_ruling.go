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

func (e *Engine) SetDisguiseSelfRuling(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.DisguiseRuling) error {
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
	if json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.CohortEntitledAt(&envelope.Build, srd521.CasterClassLevel(sheet), srd521.DisguiseSelfSpell) {
		return ErrRulingNotFound
	}
	if r.Scene != *pc.CurrentLocationID || !game.ValidateDisguiseRuling(ctx, tx, campaign, owner, actor, r, true) {
		return RulingRefusal{Reason: "Invalid witnessed body, disguise, gear or observer."}
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.DisguiseRulingKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (e *Engine) SetDisguiseAudience(ctx context.Context, campaign, owner, actor uuid.UUID, a srd521.DisguiseAudience) error {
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
	var outer map[string]json.RawMessage
	var m srd521.DisguiseMark
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if pc.CurrentLocationID == nil || *pc.CurrentLocationID != a.Scene || pc.Status != "active" || pc.HP <= 0 || json.Unmarshal(pc.Stats, &outer) != nil || json.Unmarshal(outer[srd521.DisguiseMarkKey], &m) != nil || m.Caster != actor || m.Cast != a.Cast || !m.Live(now) || !game.VerifiedDisguise(ctx, tx, campaign, m) || !game.ValidateDisguiseAudience(ctx, tx, campaign, owner, actor, a) {
		return RulingRefusal{Reason: "No current exact witnessed body disguise and audience."}
	}
	raw, err := json.Marshal(a)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, actor, srd521.DisguiseAudienceKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
