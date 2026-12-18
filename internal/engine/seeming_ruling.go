package engine

import (
	"context"
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"slices"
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

func (e *Engine) SetSeemingAudience(ctx context.Context, campaign, owner, actor uuid.UUID, a srd521.DisguiseAudience) error {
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
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	var outer map[string]json.RawMessage
	var marks []srd521.SeemingMark
	if pc.CurrentLocationID == nil || *pc.CurrentLocationID != a.Scene || pc.Status != "active" || pc.HP <= 0 || json.Unmarshal(pc.Stats, &outer) != nil || json.Unmarshal(outer[srd521.SeemingMarkKey], &marks) != nil || !game.ValidateDisguiseAudience(ctx, tx, campaign, owner, actor, a) {
		return RulingRefusal{Reason: "Invalid current per-recipient audience."}
	}
	found := slices.ContainsFunc(marks, func(m srd521.SeemingMark) bool {
		return m.Cast == a.Cast && m.Recipient == actor && m.Live(now) && game.VerifiedSeeming(ctx, tx, campaign, m)
	})
	if !found {
		return RulingRefusal{Reason: "No exact live Seeming source on this recipient."}
	}
	var list []srd521.DisguiseAudience
	if len(outer[srd521.SeemingAudienceKey]) > 0 && json.Unmarshal(outer[srd521.SeemingAudienceKey], &list) != nil {
		return ErrActionRefresh
	}
	list = slices.DeleteFunc(list, func(x srd521.DisguiseAudience) bool {
		return x.Cast == a.Cast || !slices.ContainsFunc(marks, func(m srd521.SeemingMark) bool { return m.Cast == x.Cast && m.Live(now) })
	})
	if len(list) >= 64 {
		return ErrActionRefresh
	}
	list = append(list, a)
	raw, err := json.Marshal(list)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, actor, srd521.SeemingAudienceKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
