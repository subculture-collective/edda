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

func (e *Engine) DeclareGlassBottle(ctx context.Context, campaign, owner uuid.UUID, d game.GlassBottleDeclaration) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if !d.Valid() {
		return RulingRefusal{Reason: "Choose the agreed AC 13, HP 2 Tiny fragile Glass Bottle profile."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location {
		return ErrRulingNotFound
	}
	target, err := game.ReadGlassBottleCandidate(ctx, tx, c, pc, d.Object)
	if err != nil {
		return err
	}
	if target == nil {
		return ErrRulingNotFound
	}
	body, err := game.GlassBottleBody()
	if err != nil {
		return err
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,ARRAY[$4::text],$1::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$2 AND id=$3 AND NOT properties ? $4::text`, raw, campaign, target.ID, srd521.ObjectBodyKey)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	return recordRuling(ctx, tx, campaign, "gm_glass_bottle", struct{}{}, "GM agreed a Glass Bottle profile for a known scene object.")
}
