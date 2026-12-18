package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) SetPrivateSanctumPlacement(ctx context.Context, campaign, owner, actor uuid.UUID, p game.SanctumPlacementInput) error {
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
	if pc.CurrentLocationID == nil || pc.Status != "active" || *pc.CurrentLocationID != p.Location {
		return ErrRulingNotFound
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.IsSpellCohortFixture(sheet) || json.Unmarshal(pc.Stats, &envelope) != nil ||
		!srd521.CohortEntitledAt(&envelope.Build, srd521.CasterClassLevel(sheet), srd521.PrivateSanctumSpell) {
		return ErrRulingNotFound
	}
	if !p.Valid() {
		return RulingRefusal{Reason: "Private Sanctum needs a known cube origin within 120 feet through a clear path, and a 5–100-foot side."}
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	placement := game.SanctumPlacement{SanctumPlacementInput: p, At: now}
	raw, err := json.Marshal(placement)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.PrivateSanctumPlacementKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func confirmPrivateSanctum(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, point game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt) error {
	p := plan.PrivateSanctum
	if p == nil || point.ID != p.Placement.Point || point.Kind != "sanctum" || !p.Placement.Valid() || pc.CurrentLocationID == nil || *pc.CurrentLocationID != p.Placement.Location {
		return ErrActionRefresh
	}
	if plan.Choice == srd521.PrivateSanctumStatus {
		if p.Prior == nil || p.Prior.Caster != pc.ID || request.Intent.SlotLevel != 0 || r.TimeAfter != r.TimeBefore {
			return ErrActionRefresh
		}
		ward := *p.Prior
		r.PrivateSanctum = &ward
		outcome := "Your known Private Sanctum has expired."
		if ward.Live(r.TimeAfter) && ward.Permanent {
			outcome = fmt.Sprintf("Your %s lasts until dispelled.", ward.Cube.Description())
		} else if ward.Live(r.TimeAfter) {
			outcome = fmt.Sprintf("Your %s is active until campaign second %d.", ward.Cube.Description(), ward.ExpiresAt)
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Known cube", Outcome: outcome})
		return nil
	}
	if request.Intent.SlotLevel != r.SlotLevel || p.Placement.At != r.TimeBefore || r.TimeAfter-r.TimeBefore != 600 {
		return ErrActionRefresh
	}
	ward, err := srd521.RenewSanctumWard(p.Prior, request.ActionID, pc.ID, p.Placement.SanctumCube, r.SlotLevel, plan.Choice == srd521.PrivateSanctumExpand, r.TimeAfter)
	if err != nil || !ward.Cube.SamePoint(p.Cube) || ward.Cube.Side != p.Cube.Side {
		return ErrActionRefresh
	}
	p.Wards[ward.Cube.Footprint()] = ward
	raw, err := json.Marshal(p.Wards)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, srd521.PrivateSanctumWardsKey, raw); err != nil {
		return err
	}
	r.PrivateSanctum = &ward
	duration := fmt.Sprintf("for 24 hours, with %d consecutive casting days", ward.Days)
	if ward.Permanent {
		duration = "until dispelled"
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Known cube", Outcome: fmt.Sprintf("Private Sanctum places your %s %s. The ward’s blocking properties are not applied in this fixture.", ward.Cube.Description(), duration)})
	return nil
}
