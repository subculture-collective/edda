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

// DeclareCreatureBetween records the owner's ruling on the creature between a
// Halfling and its foes, or withdraws it when nothing stands there.
func (e *Engine) DeclareCreatureBetween(ctx context.Context, campaign, owner uuid.UUID, r game.CreatureBetween) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if r.RulingID != uuid.Nil {
		return RulingRefusal{Reason: "The server names the ruling."}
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
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || game.CreatureBetweenRevision(pc, enc) != r.Revision || *pc.CurrentLocationID != r.Location {
		return RulingRefusal{Reason: "The turn or a position changed. Refresh and rule again.", Conflict: true}
	}
	if !r.Matches(enc) {
		return RulingRefusal{Reason: "Choose creatures of this encounter that are still up, foes to stand behind one, and a size its stat block allows."}
	}
	r.Revision, r.RulingID = game.CreatureBetweenPose(pc, enc), uuid.New()
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$4::text],$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, pc.ID, campaign, game.CreatureBetweenKey)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	return recordRuling(ctx, tx, campaign, game.CreatureBetweenTool, map[string]any{"ruling_id": r.RulingID}, r.Text(pc.Name, enc))
}
