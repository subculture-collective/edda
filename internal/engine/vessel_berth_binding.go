package engine

import (
	"context"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// VesselBerthBinding records a GM's scene binding for an already-berthed
// vessel at a particular revision. It does not move or board anything.
type VesselBerthBinding struct {
	ActorID    uuid.UUID `json:"actor_id"`
	LocationID uuid.UUID `json:"location_id"`
	Revision   int       `json:"vessel_revision"`
}

// VesselBerthView supplies operands for an owner attestation. CurrentSceneID
// describes the actor, never an inferred physical location of the vessel.
type VesselBerthView struct {
	VesselID       uuid.UUID           `json:"vessel_id"`
	VesselName     string              `json:"vessel_name"`
	ActorID        uuid.UUID           `json:"actor_id"`
	CurrentSceneID uuid.UUID           `json:"current_scene_id"`
	Revision       int                 `json:"vessel_revision"`
	Binding        *VesselBerthBinding `json:"binding"`
}

func (e *Engine) VesselBerthLocation(ctx context.Context, campaign, owner, vessel, actor uuid.UUID) (*VesselBerthView, error) {
	return e.vesselBerthLocation(ctx, campaign, owner, vessel, actor, nil)
}

func (e *Engine) BindVesselBerthLocation(ctx context.Context, campaign, owner, vessel uuid.UUID, binding VesselBerthBinding) (*VesselBerthBinding, error) {
	if binding.LocationID == uuid.Nil || binding.Revision < 1 {
		return nil, RulingRefusal{Reason: "Choose a known current scene and an exact vessel revision."}
	}
	view, err := e.vesselBerthLocation(ctx, campaign, owner, vessel, binding.ActorID, &binding)
	if err != nil {
		return nil, err
	}
	return view.Binding, nil
}

func (e *Engine) vesselBerthLocation(ctx context.Context, campaign, owner, vessel, actor uuid.UUID, binding *VesselBerthBinding) (*VesselBerthView, error) {
	if owner == uuid.Nil || actor == uuid.Nil || vessel == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.CurrentLocationID == nil {
		return nil, ErrRulingNotFound
	}
	_, t, err := rulingTransport(ctx, tx, campaign, vessel)
	if err != nil {
		return nil, err
	}
	if !t.OwnedBy(actor) || t.Kind != srd521.TransportVessel {
		return nil, ErrRulingNotFound
	}
	if _, ok := srd521.VesselRowNamed(t.RowID); !ok {
		return nil, ErrRulingNotFound
	}
	if t.State.Berth == nil || !t.State.Berth.Berthed {
		if binding == nil {
			return nil, nil
		}
		return nil, conflict("The vessel must already be berthed.")
	}
	view := &VesselBerthView{VesselID: t.ID, VesselName: t.Title(), ActorID: actor, CurrentSceneID: *pc.CurrentLocationID, Revision: t.Revision}
	if binding != nil {
		if *pc.CurrentLocationID != binding.LocationID {
			return nil, ErrRulingNotFound
		}
		if t.Revision != binding.Revision {
			return nil, conflict("The vessel changed; refresh its revision.")
		}
		if _, err := tx.Exec(ctx, `INSERT INTO srd521_vessel_berth_bindings (campaign_id,vessel_id,actor_id,location_id,vessel_revision)
VALUES ($1,$2,$3,$4,$5) ON CONFLICT (vessel_id,vessel_revision) DO NOTHING`, campaign, vessel, actor, binding.LocationID, t.Revision); err != nil {
			return nil, err
		}
	}
	var observed VesselBerthBinding
	err = tx.QueryRow(ctx, `SELECT actor_id,location_id,vessel_revision FROM srd521_vessel_berth_bindings
WHERE campaign_id=$1 AND vessel_id=$2 AND actor_id=$3 AND vessel_revision=$4`, campaign, vessel, actor, t.Revision).
		Scan(&observed.ActorID, &observed.LocationID, &observed.Revision)
	if binding == nil && errors.Is(err, pgx.ErrNoRows) {
		return view, nil
	}
	if binding == nil && err == nil && observed.LocationID != *pc.CurrentLocationID {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if binding != nil {
		if observed != *binding {
			return nil, conflict("This vessel revision already has a berth binding.")
		}
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
	}
	view.Binding = &observed
	return view, nil
}
