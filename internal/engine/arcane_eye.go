package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) SetArcaneEyeRuling(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.ArcaneEyeRuling) error {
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
	if pc.Status != "active" || pc.HP <= 0 || !r.Valid(r.Cast == uuid.Nil) {
		return RulingRefusal{Reason: "Invalid Arcane Eye site, route, or visual observation."}
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err != nil || !srd521.IsSpellCohortFixture(sheet) || json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build.Casting == nil || !srd521.CohortEntitledAt(&envelope.Build, srd521.CasterClassLevel(sheet), srd521.ArcaneEyeSpell) {
		return ErrRulingNotFound
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	turn, err := game.DragonRulingTurn(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if r.Cast == uuid.Nil {
		if pc.CurrentLocationID == nil || r.Location != *pc.CurrentLocationID {
			return ErrRulingNotFound
		}
	} else {
		sensor := game.ReadArcaneEye(pc.Stats, actor, envelope.Build.Casting.Concentration, now)
		if sensor == nil || sensor.Cast != r.Cast || slices.Contains(sensor.Routes, r.Route) || (r.Route == uuid.Nil && r.Location != sensor.Location) {
			return ErrRulingNotFound
		}
		if r.Route != uuid.Nil {
			var exists bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM locations WHERE campaign_id=$1 AND id=$2)", campaign, r.Location).Scan(&exists); err != nil {
				return err
			}
			if !exists {
				return ErrRulingNotFound
			}
		}
	}
	raw, err := json.Marshal(game.ArcaneEyeDraft{Ruling: r, At: now, Turn: turn})
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.ArcaneEyeRulingKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func confirmArcaneEye(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pcID uuid.UUID, p *game.CohortPlan, req PreparedAction, r *srd521.CohortCastReceipt) error {
	if p.ArcaneEye == nil || r.After == nil {
		return ErrActionRefresh
	}
	rule := p.ArcaneEye.Ruling
	sensor := srd521.ArcaneEyeSensor{Cast: req.ActionID, Caster: pcID, Location: rule.Location, StartedAt: r.After.StartedAt, ExpiresAt: r.After.ExpiresAt}
	out := "An invisible, invulnerable Arcane Eye hovers at the authorized point. It transmits visual information in all directions with Darkvision to 30 feet."
	if prior := p.ArcaneEye.Sensor; prior != nil {
		sensor = *prior
		out = "You look through the eye."
		if p.Choice == srd521.ArcaneEyeMove {
			sensor.Moves++
			sensor.Routes = append(sensor.Routes, rule.Route)
			sensor.Location = rule.Location
			out = fmt.Sprintf("Arcane Eye moves %d feet.", *rule.DistanceFeet)
		}
	}
	if !sensor.Live(pcID, r.After, r.TimeAfter) {
		return ErrActionRefresh
	}
	raw, err := json.Marshal(sensor)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats-'srd521_arcane_eye_ruling',ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, pcID, srd521.ArcaneEyeStateKey, raw); err != nil {
		return err
	}
	if rule.Visible && rule.Observation != "" {
		out += " " + rule.Observation
	}
	sensor.Routes = nil
	r.ArcaneEye = &sensor
	r.Results = append(r.Results, srd521.CohortResult{Target: "Arcane Eye", Outcome: out})
	return nil
}
