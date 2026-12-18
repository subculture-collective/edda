package engine

import (
	"context"
	"encoding/json"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) SetClairvoyanceRuling(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.ClairvoyanceRuling) error {
	if owner == uuid.Nil || actor == uuid.Nil {
		return ErrRulingNotFound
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
	if json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.CohortEntitledAt(&envelope.Build, srd521.CasterClassLevel(sheet), srd521.ClairvoyanceSpell) {
		return ErrRulingNotFound
	}
	if !r.Valid(*pc.CurrentLocationID) {
		return RulingRefusal{Reason: "Invalid Clairvoyance location facts."}
	}
	location, err := game.ReadClairvoyanceLocation(ctx, tx, c, pc, r, true)
	if err != nil {
		return err
	}
	if location == nil {
		return ErrRulingNotFound
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.ClairvoyanceRulingKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func confirmClairvoyance(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, request PreparedAction, r *srd521.CohortCastReceipt) error {
	p := plan.Clairvoyance
	if p == nil || p.Focus == nil || r.After == nil || r.After.Spell != srd521.ClairvoyanceSpell || r.After.ID != request.ActionID.String() || r.TimeAfter-r.TimeBefore != 600 {
		return ErrActionRefresh
	}
	s := srd521.ClairvoyanceSensor{Cast: request.ActionID, Caster: pc.ID, Destination: p.Ruling.Destination, Mode: plan.Choice, StartedAt: r.After.StartedAt, ExpiresAt: r.After.ExpiresAt}
	if !s.Live(pc.ID, r.After, r.TimeAfter) {
		return ErrActionRefresh
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	// The physical focus is retained; the sensor is not a targetable item or
	// creature, and its location cannot be changed by a new GM placement.
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, srd521.ClairvoyanceSensorKey, raw); err != nil {
		return err
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Authorized location", Outcome: "A fixed invisible, intangible, invulnerable sensor appears for your Concentration, up to 10 minutes. The focus is retained. No remote observations are disclosed."})
	return nil
}
