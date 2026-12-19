package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) DeclareBullseye(ctx context.Context, campaign, owner uuid.UUID, r game.BullseyeRuling) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if r.RulingID != uuid.Nil {
		return RulingRefusal{Reason: "Cone receipt ID is server-owned."}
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
	if c.RulesVersion != domain.RulesVersionSRD521 || c.Status != domain.CampaignStatusActive {
		return ErrRulingNotFound
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	facts, err := game.ReadBullseyeFacts(ctx, tx, c, pc, true)
	if err != nil {
		return err
	}
	m, err := game.BindBullseye(r, pc, facts, enc)
	if err != nil {
		return RulingRefusal{Reason: err.Error(), Conflict: true}
	}
	m.Ruling.RulingID = uuid.New()
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_bullseye_beam}',$1::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$2 AND id=$3`, raw, campaign, pc.ID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	return recordRuling(ctx, tx, campaign, "gm_bullseye_lantern", map[string]any{"receipt_id": m.Ruling.RulingID, "fingerprint": game.BullseyeFingerprint(*m)}, "GM confirmed the actual Bullseye Lantern cone's known membership.")
}
