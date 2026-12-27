package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmGlibness(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, request PreparedAction, r *srd521.CohortCastReceipt) error {
	if !srd521.GlibnessFollowUp(plan.Choice) {
		state := srd521.GlibnessState{CastID: request.ActionID, StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + srd521.GlibnessDuration}
		raw, err := json.Marshal(state)
		if err != nil {
			return err
		}
		if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats-$3,ARRAY[$4::text],$5::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.GlibnessWindowKey, srd521.GlibnessStateKey, raw); err != nil {
			return err
		}
		r.Glibness = &srd521.GlibnessReceipt{Effect: &state}
		r.Results = append(r.Results, srd521.CohortResult{Target: pc.Name, Outcome: "Glibness for one hour: immediately after your own Charisma check, choose to keep the kept d20 or replace its rolled number with 15. Magic that tells whether you speak the truth shows that you do, whatever you say."})
		return nil
	}
	if request.Intent.SlotLevel != 0 || plan.Glibness == nil || plan.Glibness.State == nil || !plan.Glibness.State.Live(r.TimeAfter) {
		return ErrActionRefresh
	}
	if plan.Choice == srd521.GlibnessDismiss {
		r.Reason = "Glibness dismissed without a spell slot or action."
		return guarded(ctx, tx, "UPDATE player_characters SET stats=stats-$3-$4,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2", pc.ID, campaign, srd521.GlibnessStateKey, srd521.GlibnessWindowKey)
	}
	if plan.Glibness.Window == nil {
		return ErrActionRefresh
	}
	outcome, err := srd521.ResolveGlibness(*plan.Glibness.Window, plan.Choice)
	if err != nil {
		return ErrActionRefresh
	}
	r.Glibness = outcome
	if outcome.Replacement != nil {
		r.Reason = fmt.Sprintf("Glibness: replace the kept d20 result %d with 15; the original modifiers stay. Final check total %d (was %d).", outcome.Replacement.Rolled, outcome.Final.Total, outcome.Original.Total)
	} else {
		r.Reason = fmt.Sprintf("Glibness: keep your original check total %d.", outcome.Final.Total)
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: pc.Name, Outcome: r.Reason})
	// This immediate choice closes the other raw-roll window if one was open;
	// no extra rolls, no further substitute on the same original roll.
	return guarded(ctx, tx, "UPDATE player_characters SET stats=stats-$3-'srd521_heroic_window',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2", pc.ID, campaign, srd521.GlibnessWindowKey)
}
func openGlibnessCheck(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, checkID uuid.UUID, turn int, r srd521.CheckReceipt) error {
	if _, ok := srd521.GlibnessKept(r); !ok {
		return nil
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	state := game.ReadGlibness(pc.Stats, now)
	if state == nil {
		return nil
	}
	w := srd521.GlibnessWindow{CheckID: checkID, CastID: state.CastID, Turn: turn, Receipt: r}
	if !w.Valid() {
		return nil
	}
	raw, err := json.Marshal(w)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.GlibnessWindowKey, raw)
}
