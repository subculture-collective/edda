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

func confirmScryingObservation(plan *game.CohortPlan, r *srd521.CohortCastReceipt) error {
	p := plan.Scrying
	if p == nil || p.Sensor == nil || p.View == nil || r.After == nil || r.After.ID != p.Sensor.Sensor.Cast.String() || !p.Sensor.PlaneKnown || p.Sensor.Blocked || p.View.At != r.TimeAfter {
		return ErrActionRefresh
	}
	if p.View.Seeing != "" {
		r.Results = append(r.Results, srd521.CohortResult{Target: "Seeing through the sensor", Outcome: p.View.Seeing})
	}
	if p.View.Hearing != "" {
		r.Results = append(r.Results, srd521.CohortResult{Target: "Hearing through the sensor", Outcome: p.View.Hearing})
	}
	if len(r.Results) == 0 {
		return ErrActionRefresh
	}
	return nil
}
func (e *Engine) SetScryingView(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.ScryingViewRuling) error {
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
	if pc.Status != "active" || !r.Valid() {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	p, err := game.ReadLiveScryingSensor(ctx, tx, campaign, actor, now, true)
	if err != nil {
		return err
	}
	if p == nil || p.Blocked || p.Sensor.Cast != r.Cast || p.CasterLocation != r.CasterLocation || p.TargetLocation != r.TargetLocation {
		return ErrRulingNotFound
	}
	raw, err := json.Marshal(srd521.ScryingView{ScryingViewRuling: r, At: now, TargetRevision: p.TargetRevision})
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.ScryingViewKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (e *Engine) SetScryingOrb(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.ClairvoyanceOrbRuling) error {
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
	if pc.Status != "active" || pc.CurrentLocationID == nil || !r.Valid(*pc.CurrentLocationID) {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	p, err := game.ReadLiveScryingSensor(ctx, tx, campaign, r.Caster, now, true)
	if err != nil {
		return err
	}
	if p == nil || !p.PlaneKnown || p.Blocked || p.Sensor.Cast != r.Cast || p.TargetLocation != r.Location {
		return ErrRulingNotFound
	}
	raw, err := json.Marshal(srd521.ScryingOrbAccess{ClairvoyanceOrbAccess: srd521.ClairvoyanceOrbAccess{ClairvoyanceOrbRuling: r, At: now}, TargetRevision: p.TargetRevision})
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.ScryingOrbKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
