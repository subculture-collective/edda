package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// SceneForm is what the owner can answer about the scene of a spell or other
// power, or nil for one that asks nothing.
func (e *Engine) SceneForm(ctx context.Context, campaign, owner uuid.UUID, subject game.SceneSubject) (*game.SceneForm, error) {
	c, pc, err := e.ruledCharacter(ctx, campaign, owner, uuid.Nil)
	if err != nil {
		return nil, err
	}
	return game.SceneFormFor(ctx, e.baseDB, c, pc, subject, false)
}

// DeclareScene records the owner's answer to a spell's scene form: who stands
// in an area, what an omen says, where a point is.
func (e *Engine) DeclareScene(ctx context.Context, campaign, owner uuid.UUID, r game.SceneRulingRequest) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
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
	form, err := game.SceneFormFor(ctx, tx, c, pc, r.SceneSubject, true)
	if err != nil {
		return err
	}
	if form == nil {
		return RulingRefusal{Reason: "That spell asks nothing about the scene here."}
	}
	if form.Location != r.Location || form.Revision != r.Revision {
		return RulingRefusal{Reason: "The scene changed. Refresh and rule again.", Conflict: true}
	}
	ruling, err := form.Answer(r.Values)
	if err != nil {
		return RulingRefusal{Reason: err.Error()}
	}
	for key, value := range ruling.Facts {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$4::text],$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, pc.ID, campaign, key)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrRulingNotFound
		}
	}
	return recordRuling(ctx, tx, campaign, game.SceneRulingTool, r.SceneSubject, ruling.Text)
}
