package engine

import (
	"context"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) OpenDeckhandAgreement(ctx context.Context, campaign, owner, actor uuid.UUID, offer game.DeckhandOffer) (uuid.UUID, error) {
	if owner == uuid.Nil || actor == uuid.Nil {
		return uuid.Nil, ErrRulingNotFound
	}
	record, err := e.openEconomyRecord(ctx, campaign, owner, game.RecordCharge, func(tx pgx.Tx) (*uuid.UUID, string, any, error) {
		c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, "", nil, ErrRulingNotFound
		}
		if err != nil {
			return nil, "", nil, err
		}
		facts, err := game.BindDeckhandOffer(ctx, tx, c, pc, offer)
		if errors.Is(err, game.ErrDeckhandUnavailable) {
			return nil, "", nil, ErrRulingNotFound
		}
		return &actor, "", facts, err
	})
	if err != nil {
		return uuid.Nil, err
	}
	return record.ID, nil
}

func (e *Engine) ReadDeckhandAgreement(ctx context.Context, campaign, owner, actor, scene, charge uuid.UUID) (game.DeckhandReview, error) {
	if owner == uuid.Nil || actor == uuid.Nil || scene == uuid.Nil || charge == uuid.Nil {
		return game.DeckhandReview{}, ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return game.DeckhandReview{}, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return game.DeckhandReview{}, ErrRulingNotFound
	}
	if err != nil {
		return game.DeckhandReview{}, err
	}
	review, err := game.ReviewDeckhandCharge(ctx, tx, c, pc, scene, charge)
	if errors.Is(err, game.ErrDeckhandUnavailable) {
		return game.DeckhandReview{}, ErrRulingNotFound
	}
	return review, err
}
