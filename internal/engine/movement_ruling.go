package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DeclareMovementStep adjudicates the next movement step for the campaign
// owner's active player. It never changes movement or rolls a check.
func (e *Engine) DeclareMovementStep(ctx context.Context, campaign, owner uuid.UUID, r game.MovementRuling) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if r.IceID != nil {
		return RulingRefusal{Reason: "An ice ruling ID is server owned."}
	}
	if err := r.Validate(); err != nil {
		return RulingRefusal{Reason: err.Error()}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, r.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	current, err := game.ReadMovementRuling(pc.Stats)
	if err != nil {
		return err
	}
	iceRule := r.Ice != "" || encounter.IceTracked() || current != nil && current.Ice != ""
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.CurrentLocationID == nil || *pc.CurrentLocationID != r.Location || func() bool {
		if iceRule {
			return game.IceDeclarationRevision(pc, encounter) != r.Revision
		}
		return game.MovementRulingRevision(pc, encounter) != r.Revision
	}() {
		return RulingRefusal{Reason: "Refresh the current movement scene before ruling.", Conflict: true}
	}
	if iceRule {
		if r.Ice == "" {
			return RulingRefusal{Reason: "Explicit ice transition required."}
		}
		if err := encounter.IceStep(pc.ID, *pc.CurrentLocationID, r.Ice, r.IceStepKind); err != nil {
			return RulingRefusal{Reason: err.Error()}
		}
		r.Revision = game.MovementRulingRevision(pc, encounter)
		id := uuid.New()
		r.IceID = &id
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_movement_step}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, pc.ID, campaign); err != nil {
		return err
	}
	text := fmt.Sprintf("GM ruling: next %s step, check %s.", r.Mode, r.Check)
	if r.Ice != "" {
		text += fmt.Sprintf(" Known ice %s, actual next action %s.", r.Ice, r.IceStepKind)
	}
	return recordRuling(ctx, tx, campaign, "gm_declare_movement_step", r, text)
}
