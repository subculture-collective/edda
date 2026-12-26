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
	return e.declareScene(ctx, campaign, owner, r, func(ruled string) string { return ruled })
}

// sceneOpen refuses a request for a form that asks nothing, or one that the
// scene has moved on from.
func sceneOpen(form *game.SceneForm, r game.SceneRulingRequest) error {
	if form == nil {
		return RulingRefusal{Reason: "That spell asks nothing about the scene here."}
	}
	if form.Location != r.Location || form.Revision != r.Revision {
		return RulingRefusal{Reason: "The scene changed. Refresh and rule again.", Conflict: true}
	}
	return nil
}

// declareScene records the answers to a form. said words the history entry.
func (e *Engine) declareScene(ctx context.Context, campaign, owner uuid.UUID, r game.SceneRulingRequest, said func(string) string) error {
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
	if err := sceneOpen(form, r); err != nil {
		return err
	}
	ruling, err := form.Answer(r.Values)
	if err != nil {
		return RulingRefusal{Reason: err.Error()}
	}
	for _, place := range ruling.Places {
		if err := game.KeepPlace(ctx, tx, campaign, place); err != nil {
			return err
		}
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
	for _, c := range ruling.Creatures {
		if err := saveSceneCreature(ctx, tx, campaign, c); err != nil {
			return err
		}
	}
	return recordRuling(ctx, tx, campaign, game.SceneRulingTool, r.SceneSubject, said(ruling.Text))
}

// saveSceneCreature stores what a ruling says about one creature or character on
// that creature. Recorded Hit Points stay as they are.
func saveSceneCreature(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, c game.SceneCreatureFacts) error {
	table, column := "npcs", "properties"
	if c.Party {
		table, column = "player_characters", "stats"
	}
	for key, value := range c.Facts {
		query, args := `UPDATE `+table+` SET `+column+`=`+column+`-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, []any{c.ID, campaign, key}
		if value != nil {
			raw, err := json.Marshal(value)
			if err != nil {
				return err
			}
			query, args = `UPDATE `+table+` SET `+column+`=jsonb_set(COALESCE(`+column+`,'{}'::jsonb),ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, append(args, raw)
		}
		if err := guarded(ctx, tx, query, args...); err != nil {
			return err
		}
	}
	if c.HP > 0 {
		return guarded(ctx, tx, `UPDATE npcs SET hp=$3,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive AND hp IS NULL`, c.ID, campaign, c.HP)
	}
	return nil
}
