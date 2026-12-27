package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) SetCircleTeleport(ctx context.Context, campaign, owner, actor uuid.UUID, r srd521.CircleRuling) error {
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
	if pc.CurrentLocationID == nil || pc.Status != "active" || c.Status != domain.CampaignStatusActive {
		return ErrRulingNotFound
	}
	if err := mayRule(ctx, tx, pc, srd521.TeleportCircleSpell); err != nil {
		return err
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
			if c.Plane != "material" || c.WorldID != uuid.Nil {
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
		if r.Observed.WorldID != uuid.Nil {
			floor, err := game.ReadCircleFloor(ctx, tx, campaign, r.Observed.WorldID, true)
			if err != nil {
				return err
			}
			if floor == nil || floor.Provenance == "" || floor.Sigil == "" {
				return refusal
			}
			r.Observed = &srd521.CircleSigil{WorldID: floor.ID, Location: floor.Scene, Plane: floor.Plane, Sequence: floor.Sigil, Permanent: true}
		}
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
	state.RulingActorAt = nil
	if r.Placement != nil {
		p := r.Placement
		if p.Scene != *pc.CurrentLocationID || p.Destination == uuid.Nil {
			return refusal
		}
		dest := p.Destination
		if known := state.Find(dest); known != nil && known.WorldID != uuid.Nil {
			floor, err := game.ReadCircleFloor(ctx, tx, campaign, known.WorldID, true)
			if err != nil {
				return err
			}
			if floor == nil || floor.Provenance == "" || floor.Sigil != known.Sequence || floor.Plane != known.Plane || floor.Scene != known.Location {
				return refusal
			}
			dest = floor.Scene
		}
		if p.SceneRevision != "" {
			return refusal
		}
		if p.FloorID != uuid.Nil {
			if state.Find(p.Destination) == nil ||
				!p.Ground || p.Radius != 5 || p.Distance < 0 || p.Distance > 10 ||
				p.ActorRevision == nil || !pc.UpdatedAt.Equal(*p.ActorRevision) {
				return RulingRefusal{Reason: "Refresh the actual actor and anchored solid-floor ruling.", Conflict: true}
			}
			floor, err := game.ReadCircleFloor(ctx, tx, campaign, p.FloorID, true)
			if err != nil {
				return err
			}
			if floor == nil || floor.Scene != p.Scene || floor.Plane != p.Plane {
				return refusal
			}
			if _, ok, err := game.CircleClock(ctx, tx, campaign, true); err != nil {
				return err
			} else if !ok {
				return refusal
			}
			if _, rev, err := game.CircleLocation(ctx, tx, campaign, p.Scene, true); err != nil {
				return err
			} else if rev == "" {
				return refusal
			} else {
				p.SceneRevision = rev
			}
			var at time.Time
			if err := tx.QueryRow(ctx, "SELECT now()").Scan(&at); err != nil {
				return err
			}
			state.RulingActorAt = &at
		} else if p.ActorRevision != nil {
			return refusal
		}
		name, _, err := game.CircleLocation(ctx, tx, campaign, dest, true)
		if err != nil {
			return err
		}
		if name == "" {
			return refusal
		}
	}
	// Only the storyteller's answers say the rest.
	r.Initial, r.Scene, r.Refused, r.Unseen = nil, uuid.Nil, "", ""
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
	if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=now() WHERE id=$1 AND campaign_id=$2", actor, campaign, srd521.TeleportCircleKey, raw); err != nil {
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
		if state.Find(p.Sigil.Address()) != nil || r.TimeAfter != r.TimeBefore {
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
		state.Portal = &srd521.CirclePortal{Cast: request.ActionID, Scene: *pc.CurrentLocationID, Destination: p.Sigil.Address(), At: r.TimeAfter, Ends: r.TimeAfter + 6}
		outcome := "Drew a circle with a radius of 5 feet, linked to the known permanent circle. A portal is open in it until the end of your next turn: go through it, or send others."
		if err := game.AddStoryMagic(ctx, tx, campaign, pc.ID, r.TimeBefore, game.StoryMagic{Cast: request.ActionID, Spell: plan.Spell.ID, Slot: r.SlotLevel,
			Location: *pc.CurrentLocationID, At: r.TimeAfter, Until: r.TimeAfter + srd521.CircleOpenSeconds, To: &p.To}); err != nil {
			return err
		}
		streak, earned, err := recordCirclePaidDay(ctx, tx, campaign, pc.ID, request.ActionID, p, r.TimeAfter)
		if err != nil {
			return err
		}
		if earned {
			outcome += " This floor now holds a permanent circle; its sigil can be observed and studied separately."
		} else if streak > 0 {
			outcome += fmt.Sprintf(" This floor has %d consecutive paid casting days for you.", streak)
		}
		r.Results = append(r.Results, srd521.CohortResult{Target: "Teleportation Circle", Outcome: outcome})
	}
	state.Ruling = srd521.CircleRuling{}
	state.RulingActorAt = nil
	if !state.Valid() {
		return ErrActionRefresh
	}
	raw, err := game.EncodeCircleState(state)
	if err != nil {
		return err
	}
	return guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2", pc.ID, campaign, srd521.TeleportCircleKey, raw)
}
