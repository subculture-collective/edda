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

func (e *Engine) SetScryingLocation(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.ScryingLocationRuling) error {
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
	if json.Unmarshal(pc.Stats, &envelope) != nil || !srd521.CohortEntitledAt(&envelope.Build, srd521.CasterClassLevel(sheet), srd521.ScryingSpell) {
		return ErrRulingNotFound
	}
	if !r.Valid(*pc.CurrentLocationID) {
		return RulingRefusal{Reason: "Scrying a location requires actual prior sight and same-plane facts."}
	}
	found, err := game.ReadScryingLocation(ctx, tx, campaign, pc, r, true)
	if err != nil {
		return err
	}
	if found == nil {
		return ErrRulingNotFound
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.ScryingLocationRulingKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func confirmScryingLocation(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, request PreparedAction, r *srd521.CohortCastReceipt) error {
	p := plan.Scrying
	if p == nil || p.Fixed == nil || p.Focus == nil || r.After == nil || r.TimeAfter-r.TimeBefore != 600 {
		return ErrActionRefresh
	}
	s := srd521.ScryingLocationSensor{Cast: request.ActionID, Caster: pc.ID, InitialCasterLocation: p.Fixed.Ruling.CasterLocation, Location: p.Fixed.Ruling.Location, StartedAt: r.After.StartedAt, ExpiresAt: r.After.ExpiresAt}
	if !s.Live(pc.ID, r.After, r.TimeAfter) {
		return ErrActionRefresh
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, srd521.ScryingLocationSensorKey, raw); err != nil {
		return err
	}
	// Do not roll a creature save, write a creature attempt or start cooldown.
	receipt := &srd521.ScryingReceipt{Subject: "Authorized previously seen location", Outcome: "A stationary invisible, intangible sensor appears at the previously seen location for your Concentration, up to 10 minutes. No creature save. Current authorized observations are private.", SensorActive: true}
	r.Scrying = receipt
	r.Results = append(r.Results, srd521.CohortResult{Target: receipt.Subject, Outcome: receipt.Outcome})
	return nil
}
