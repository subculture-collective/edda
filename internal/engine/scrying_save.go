package engine

import (
	"context"
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmScryingSave(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, request PreparedAction, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt, dice srd521.Dice) (bool, error) {
	p := plan.Scrying
	if p == nil || p.Focus == nil || p.Subject.Defense == nil || p.Subject.ID != p.Ruling.Target || srd521.ScryingBlocked(p.Attempts, p.Subject.ID, r.TimeBefore) {
		return false, ErrActionRefresh
	}
	mod, ok := p.Ruling.Modifier()
	if !ok {
		return false, ErrActionRefresh
	}
	// The source's special knowledge and connection modifiers apply to this
	// creature's real Wisdom save; its dice and total are never player-facing.
	beacon, err := game.BeaconOfHopeCastID(ctx, tx, campaign, p.Subject.ID, r.TimeBefore)
	if err != nil {
		return false, err
	}
	wards, err := game.ReadWards(ctx, tx, campaign, p.Subject.ID, r.TimeBefore, nil)
	if err != nil {
		return false, err
	}
	warded, _ := wards.Advantage(srd521.SavingThrow, "wisdom")
	save, err := (srd521.AreaSave{DC: srd521.SpellSaveDC(sheet), Modifier: p.Subject.Defense.Wisdom + mod, Advantage: p.Subject.Defense.MagicResistance || beacon != "" || len(warded) > 0}).Roll(dice)
	if err != nil {
		return false, err
	}
	a := srd521.ScryingAttempt{CastID: request.ActionID, Target: p.Subject.ID, At: r.TimeAfter, Modifier: mod, Save: save}
	if !a.Valid() {
		return false, ErrActionRefresh
	}
	raw, err := json.Marshal(append(slices.Clone(p.Attempts), a))
	if err != nil {
		return false, err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, srd521.ScryingAttemptsKey, raw); err != nil {
		return false, err
	}
	receipt := &srd521.ScryingReceipt{Subject: p.Subject.Name}
	if save.Success {
		receipt.Outcome = "The subject resists; no effect. You cannot Scry on this subject for 24 hours."
	} else {
		receipt.Outcome = "The subject failed its save. Edda records the spell and its Concentration, but not what the sensor sees or where it moves."
		receipt.SensorPending = true
		if p.Ruling.SensorDistance != nil {
			if r.After == nil {
				return false, ErrActionRefresh
			}
			s := srd521.ScryingSensor{Cast: request.ActionID, Caster: pc.ID, Target: p.Subject.ID, InitialCasterLocation: p.Ruling.CasterLocation, InitialTargetLocation: p.Subject.Location, RelativeDistance: *p.Ruling.SensorDistance, StartedAt: r.After.StartedAt, ExpiresAt: r.After.ExpiresAt}
			if !s.Live(pc.ID, r.After, r.TimeAfter) {
				return false, ErrActionRefresh
			}
			raw, err := json.Marshal(s)
			if err != nil {
				return false, err
			}
			if err := guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, srd521.ScryingSensorKey, raw); err != nil {
				return false, err
			}
			receipt.SensorPending = false
			receipt.SensorActive = true
			receipt.Outcome = "The subject failed its save. An invisible, intangible sensor appears within 10 feet of the subject and follows it while you concentrate. Current authorized observations are private."
		}
	}
	r.Scrying = receipt
	r.Results = append(r.Results, srd521.CohortResult{Target: receipt.Subject, Outcome: receipt.Outcome})
	return save.Success, nil
}
