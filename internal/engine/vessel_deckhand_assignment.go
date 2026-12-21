package engine

import (
	"context"
	"errors"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type VesselDeckhandRequest struct {
	ActorID      uuid.UUID `json:"actor_id"`
	SceneID      uuid.UUID `json:"location_id"`
	Revision     int       `json:"vessel_revision"`
	PaymentID    uuid.UUID `json:"payment_id"`
	EventID      uuid.UUID `json:"event_id"`
	AssignmentID uuid.UUID `json:"assignment_id"`
}

type VesselDeckhandView struct {
	PaymentID    uuid.UUID  `json:"payment_id"`
	Name         string     `json:"npc_name"`
	AssignmentID *uuid.UUID `json:"assignment_id,omitempty"`
}

// VesselDeckhandScope comes from the same locked read as the roster. The
// location is the current actor-bound berth attestation, not occupancy.
type VesselDeckhandScope struct {
	VesselID uuid.UUID `json:"vessel_id"`
	ActorID  uuid.UUID `json:"actor_id"`
	SceneID  uuid.UUID `json:"location_id"`
	Revision int       `json:"vessel_revision"`
}

type VesselDeckhandList struct {
	Scope     *VesselDeckhandScope `json:"scope"`
	Deckhands []VesselDeckhandView `json:"deckhands"`
}

func vesselDeckhandScope(ctx context.Context, tx pgx.Tx, campaign, owner, vessel, actor uuid.UUID) (domain.Campaign, domain.PlayerCharacter, *game.Transport, error) {
	if owner == uuid.Nil || actor == uuid.Nil || vessel == uuid.Nil {
		return domain.Campaign{}, domain.PlayerCharacter{}, nil, ErrRulingNotFound
	}
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		err = ErrRulingNotFound
	}
	if err != nil {
		return c, pc, nil, err
	}
	_, t, err := rulingTransport(ctx, tx, campaign, vessel)
	if err != nil {
		return c, pc, nil, err
	}
	_, known := srd521.VesselRowNamed(t.RowID)
	if !known || t.Kind != srd521.TransportVessel || !t.OwnedBy(actor) || c.Status != domain.CampaignStatusActive {
		return c, pc, nil, ErrRulingNotFound
	}
	return c, pc, t, nil
}

func vesselDeckhandBerth(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, t *game.Transport) (uuid.UUID, error) {
	if t.State.Berth == nil || !t.State.Berth.Berthed || pc.CurrentLocationID == nil || pc.Status != "active" || pc.HP <= 0 {
		return uuid.Nil, ErrRulingNotFound
	}
	var scene uuid.UUID
	err := tx.QueryRow(ctx, `SELECT location_id FROM srd521_vessel_berth_bindings WHERE campaign_id=$1 AND vessel_id=$2 AND vessel_revision=$3 AND actor_id=$4 FOR UPDATE`, campaign, t.ID, t.Revision, pc.ID).Scan(&scene)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && scene != *pc.CurrentLocationID {
		return uuid.Nil, ErrRulingNotFound
	}
	return scene, err
}

func (e *Engine) ReadVesselDeckhands(ctx context.Context, campaign, owner, vessel, actor uuid.UUID) (*VesselDeckhandList, error) {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	c, pc, t, err := vesselDeckhandScope(ctx, tx, campaign, owner, vessel, actor)
	if err != nil {
		return nil, err
	}
	out := &VesselDeckhandList{Deckhands: []VesselDeckhandView{}}
	scene, err := vesselDeckhandBerth(ctx, tx, campaign, pc, t)
	if errors.Is(err, ErrRulingNotFound) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	out.Scope = &VesselDeckhandScope{VesselID: t.ID, ActorID: pc.ID, SceneID: scene, Revision: t.Revision}
	rows, err := tx.Query(ctx, `SELECT action_id FROM srd521_coin_receipts WHERE campaign_id=$1 AND character_id=$2 AND operands ? 'deckhand_agreement' ORDER BY action_id`, campaign, actor)
	if err != nil {
		return nil, err
	}
	payments, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	for _, payment := range payments {
		a, name, err := game.LivePaidDeckhand(ctx, tx, c, pc, scene, payment)
		if errors.Is(err, game.ErrDeckhandUnavailable) {
			continue
		}
		if err != nil {
			return nil, err
		}
		v := VesselDeckhandView{PaymentID: payment, Name: name}
		var id, vesselID, paid uuid.UUID
		var rev int
		var actorRev time.Time
		err = tx.QueryRow(ctx, `SELECT assignment_id,vessel_id,vessel_revision,payment_id,actor_revision FROM srd521_vessel_deckhand_assignments WHERE campaign_id=$1 AND npc_id=$2 AND release_id IS NULL FOR UPDATE`, campaign, a.NPC).Scan(&id, &vesselID, &rev, &paid, &actorRev)
		if !errors.Is(err, pgx.ErrNoRows) {
			if err != nil {
				return nil, err
			}
			if vesselID != vessel || rev != t.Revision || !actorRev.Equal(pc.UpdatedAt) || paid != payment {
				continue
			}
			v.AssignmentID = &id
		}
		out.Deckhands = append(out.Deckhands, v)
	}
	return out, nil
}

// ChangeVesselDeckhand records or releases one private work assignment. An
// exact release remains available after ordinary berth/worker invalidation.
func (e *Engine) ChangeVesselDeckhand(ctx context.Context, campaign, owner, vessel uuid.UUID, r VesselDeckhandRequest, release bool) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if r.ActorID == uuid.Nil || r.EventID == uuid.Nil || r.AssignmentID == uuid.Nil || r.SceneID == uuid.Nil || r.Revision <= 0 || r.PaymentID == uuid.Nil || (r.EventID == r.AssignmentID) == release {
		return RulingRefusal{Reason: "Choose exact reviewed assignment operands."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	var c domain.Campaign
	var pc domain.PlayerCharacter
	var t *game.Transport
	if release {
		// Historical cleanup is not an open-vessel action. Authorize the
		// real actor first and only admit this exact still-owned vessel row.
		c, pc, err = game.ReadActionSnapshot(ctx, tx, campaign, r.ActorID, owner, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRulingNotFound
		}
		if err != nil {
			return err
		}
		if c.Status != domain.CampaignStatusActive {
			return ErrRulingNotFound
		}
		var id uuid.UUID
		err = tx.QueryRow(ctx, `SELECT id FROM srd521_transports WHERE campaign_id=$1 AND id=$2 AND character_id=$3
AND kind='vessel' AND status IN ('open','withdrawn') FOR UPDATE`, campaign, vessel, pc.ID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrRulingNotFound
		}
		if err != nil {
			return err
		}
	} else {
		c, pc, t, err = vesselDeckhandScope(ctx, tx, campaign, owner, vessel, r.ActorID)
		if err != nil {
			return err
		}
	}
	// Refuse an event already used for a different assignment or operation.
	var existingEvent uuid.UUID
	err = tx.QueryRow(ctx, `SELECT assignment_id FROM srd521_vessel_deckhand_assignments
WHERE campaign_id=$1 AND (assignment_id=$2 OR release_id=$2) FOR UPDATE`, campaign, r.EventID).Scan(&existingEvent)
	if err == nil && existingEvent != r.AssignmentID {
		return ErrRulingNotFound
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	var assigned, assignedVessel, assignedActor, assignedScene, paid uuid.UUID
	var released *uuid.UUID
	var revision int
	err = tx.QueryRow(ctx, `SELECT assignment_id,release_id,vessel_id,actor_id,scene_id,vessel_revision,payment_id FROM srd521_vessel_deckhand_assignments
WHERE campaign_id=$1 AND assignment_id=$2 FOR UPDATE`, campaign, r.AssignmentID).Scan(&assigned, &released, &assignedVessel, &assignedActor, &assignedScene, &revision, &paid)
	if err == nil {
		if assigned != r.AssignmentID || assignedVessel != vessel || assignedActor != r.ActorID || assignedScene != r.SceneID || revision != r.Revision || paid != r.PaymentID {
			return ErrRulingNotFound
		}
		if !release || released != nil && *released == r.EventID {
			return nil
		}
		if released != nil {
			return conflict("Assignment was already released.")
		}
		_, err = tx.Exec(ctx, `UPDATE srd521_vessel_deckhand_assignments SET release_id=$2 WHERE assignment_id=$1`, assigned, r.EventID)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if release {
		return ErrRulingNotFound
	}
	scene, err := vesselDeckhandBerth(ctx, tx, campaign, pc, t)
	if err != nil {
		return err
	}
	if scene != r.SceneID || t.Revision != r.Revision {
		return conflict("The vessel or actor scene changed.")
	}
	a, _, err := game.LivePaidDeckhand(ctx, tx, c, pc, scene, r.PaymentID)
	if errors.Is(err, game.ErrDeckhandUnavailable) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `INSERT INTO srd521_vessel_deckhand_assignments
(assignment_id,campaign_id,vessel_id,vessel_revision,actor_id,scene_id,npc_id,payment_id,actor_revision)
VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT DO NOTHING`, r.AssignmentID, campaign, vessel, r.Revision, r.ActorID, scene, a.NPC, r.PaymentID, pc.UpdatedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return conflict("Deckhand assignment unavailable.")
	}
	return tx.Commit(ctx)
}
