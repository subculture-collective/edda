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

func (e *Engine) SetCircleTeleport(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.CircleRuling) error {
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
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &env) != nil || !srd521.IsSpellCohortFixture(sheet) || !srd521.CohortEntitledAt(&env.Build, srd521.CasterClassLevel(sheet), srd521.TeleportCircleSpell) {
		return ErrRulingNotFound
	}
	state, exists := game.ReadCircleState(pc.Stats)
	refusal := RulingRefusal{Reason: "Invalid permanent circle or sigil facts."}
	if !exists {
		var outer map[string]json.RawMessage
		if json.Unmarshal(pc.Stats, &outer) != nil || outer[srd521.TeleportCircleKey] != nil {
			return refusal
		}
		state.Profile = "teleport-circle-v1"
		if len(r.Initial) != 2 {
			return refusal
		}
		state.Known = r.Initial
		for _, c := range r.Initial {
			if c.Plane != "material" {
				return refusal
			}
			name, _, err := game.CircleLocation(ctx, tx, campaign, c.Location, true)
			if err != nil {
				return err
			}
			if name == "" {
				return refusal
			}
		}
	} else if len(r.Initial) != 0 {
		return refusal
	}
	if r.Observed != nil {
		if !r.Observed.Valid() || r.Observed.Location != *pc.CurrentLocationID {
			return refusal
		}
		name, _, err := game.CircleLocation(ctx, tx, campaign, r.Observed.Location, true)
		if err != nil {
			return err
		}
		if name == "" {
			return refusal
		}
	}
	if r.Placement != nil {
		p := r.Placement
		if p.Scene != *pc.CurrentLocationID || p.Destination == uuid.Nil {
			return refusal
		}
		name, _, err := game.CircleLocation(ctx, tx, campaign, p.Destination, true)
		if err != nil {
			return err
		}
		if name == "" {
			return refusal
		}
	}
	r.Initial = nil
	state.Ruling = r
	state.RulingAt, err = game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if !state.Valid() {
		return refusal
	}
	raw, err := game.EncodeCircleState(state)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2", actor, campaign, srd521.TeleportCircleKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func confirmCircleTeleport(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, request PreparedAction, r *srd521.CohortCastReceipt) error {
	p := plan.CircleTeleport
	if p == nil || !p.Sigil.Valid() {
		return ErrActionRefresh
	}
	state := p.State
	if plan.Choice == srd521.TeleportCircleStudy {
		if state.Find(p.Sigil.Location) != nil || r.TimeAfter != r.TimeBefore {
			return ErrActionRefresh
		}
		r.TimeAfter += srd521.TeleportCircleSeconds
		state.Known = append(state.Known, p.Sigil)
		r.Results = append(r.Results, srd521.CohortResult{Target: "Your sigil knowledge", Outcome: "Studied and memorized the permanent circle's sequence: " + p.Sigil.Sequence})
	} else {
		if r.TimeAfter-r.TimeBefore != srd521.TeleportCircleSeconds || plan.Material == nil || state.Ruling.Placement == nil {
			return ErrActionRefresh
		}
		if err := consumeMaterial(ctx, tx, campaign, pc.ID, plan.Material); err != nil {
			return err
		}
		state.Portal = &srd521.CirclePortal{Cast: request.ActionID, Scene: *pc.CurrentLocationID, Destination: p.Sigil.Location, At: r.TimeAfter, Ends: r.TimeAfter + 6}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Teleportation Circle", Outcome: "Drew a 5-foot-radius circle linked to the known permanent sigil. The portal lasts one round; entering it is not yet qualified."})
	}
	state.Ruling = srd521.CircleRuling{}
	if !state.Valid() {
		return ErrActionRefresh
	}
	raw, err := game.EncodeCircleState(state)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2", pc.ID, campaign, srd521.TeleportCircleKey, raw)
}
