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

// GroundRulingReceipt is what DeclareGround recorded.
type GroundRulingReceipt struct {
	Kind   string `json:"kind"`
	Mode   string `json:"mode"`
	Reason string `json:"reason"`
}

// DeclareGround records the owner's ruling on what the ground of the acting
// character's whole scene is made of.
func (e *Engine) DeclareGround(ctx context.Context, campaign, owner uuid.UUID, d game.GroundDeclaration) (*GroundRulingReceipt, error) {
	if owner == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	if reason := d.Refusal(); reason != "" {
		return nil, RulingRefusal{Reason: reason}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CampaignStatusActive || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location {
		return nil, conflict("Refresh the current scene.")
	}
	current, err := game.ReadSceneGround(ctx, tx, campaign, pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	if game.GroundRevision(pc, current) != d.Revision {
		return nil, conflict("Refresh the current ground ruling.")
	}
	receipt := &GroundRulingReceipt{Kind: "ground-ruling", Mode: d.Mode, Reason: "The ground of the whole scene is stone."}
	if d.Mode != srd521.GroundStone {
		receipt.Reason = "The ground of the whole scene isn't stone."
	}
	next := game.SceneGround{ID: uuid.New(), Location: d.Location, Mode: d.Mode}
	if err := recordRuling(ctx, tx, campaign, game.GroundTool, next, receipt.Reason); err != nil {
		return nil, err
	}
	return receipt, nil
}
