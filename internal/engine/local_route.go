package engine

import (
	"context"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) ReviewLocalRoute(ctx context.Context, campaign, owner, actor uuid.UUID, name string) (*game.LocalRouteReview, error) {
	if e.baseDB == nil || owner == uuid.Nil || actor == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	c, p, err := game.ReadActionSnapshot(ctx, e.baseDB, campaign, actor, owner, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	q, err := game.ReadLocalRouteReview(ctx, e.baseDB, c, p, name, false)
	if q == nil && err == nil {
		return nil, ErrRulingNotFound
	}
	return q, err
}
func (e *Engine) LocalRouteAvailability(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.LocalRouteAvailability, error) {
	if e.baseDB == nil || owner == uuid.Nil || actor == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	c, p, err := game.ReadActionSnapshot(ctx, e.baseDB, campaign, actor, owner, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	q, err := game.ReadLocalRouteAvailability(ctx, e.baseDB, c, p)
	if q == nil && err == nil {
		return nil, ErrRulingNotFound
	}
	return q, err
}
func (e *Engine) ConfirmLocalRoute(ctx context.Context, campaign, owner uuid.UUID, d game.LocalRouteIntent, connect bool) error {
	if owner == uuid.Nil || d.ActorID == uuid.Nil || d.LocationID == uuid.Nil || d.Revision == "" || !game.ValidBanditDisclosureName(d.Name) {
		return ErrRulingNotFound
	}
	var raw []byte
	if connect {
		var err error
		raw, err = game.LocalRouteFacts(d.Facts)
		if err != nil {
			return RulingRefusal{Reason: err.Error()}
		}
	} else if len(d.Facts) != 0 {
		return RulingRefusal{Reason: "Review and reveal the name before supplying route facts."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, p, err := game.ReadActionSnapshot(ctx, tx, campaign, d.ActorID, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	q, err := game.ReadLocalRouteReview(ctx, tx, c, p, d.Name, true)
	if err != nil {
		return err
	}
	if q == nil || q.LocationID != d.LocationID {
		return ErrRulingNotFound
	}
	if q.Revision != d.Revision {
		return RulingRefusal{Reason: "Review the exact current scene and destination again.", Conflict: true}
	}
	if connect {
		if !q.Revealed {
			return RulingRefusal{Reason: "Reveal the destination name first.", Conflict: true}
		}
		ok, err := game.RecordLocalRouteEdge(ctx, tx, campaign, q, raw)
		if err != nil {
			return err
		}
		if !ok {
			return RulingRefusal{Reason: "A connection already exists; no route was replaced.", Conflict: true}
		}
		return tx.Commit(ctx)
	}
	if q.Revealed {
		return tx.Commit(ctx)
	}
	if err = game.RecordLocalRouteName(ctx, tx, campaign, q); err != nil {
		return err
	}
	return recordRuling(ctx, tx, campaign, "gm_named_destination", map[string]string{}, "The GM reveals the name "+q.Name+".")
}
