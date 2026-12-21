package engine

import (
	"context"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) PreviewBanditDisclosure(ctx context.Context, campaign, owner, actor uuid.UUID, name string) (*game.BanditDisclosureChoice, error) {
	if e.baseDB == nil || owner == uuid.Nil || actor == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	c, pc, err := game.ReadActionSnapshot(ctx, e.baseDB, campaign, actor, owner, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	choice, err := game.ReadBanditDisclosure(ctx, e.baseDB, c, pc, name, false)
	if err == nil && choice == nil {
		return nil, ErrRulingNotFound
	}
	return choice, err
}

func (e *Engine) ConfirmBanditDisclosure(ctx context.Context, campaign, owner uuid.UUID, d game.BanditDisclosureDeclaration) error {
	if owner == uuid.Nil || d.ActorID == uuid.Nil || d.LocationID == uuid.Nil || !game.ValidBanditDisclosureName(d.Name) || d.Revision == "" {
		return ErrRulingNotFound
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.ActorID, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	choice, err := game.ReadBanditDisclosure(ctx, tx, c, pc, d.Name, true)
	if err != nil {
		return err
	}
	if choice == nil || choice.LocationID != d.LocationID {
		return ErrRulingNotFound
	}
	if choice.Revision != d.Revision {
		return RulingRefusal{Reason: "Review the exact name in the current scene again before disclosing it.", Conflict: true}
	}
	saved, err := game.RecordBanditDisclosure(ctx, tx, campaign, choice)
	if err != nil {
		return err
	}
	if !saved {
		return tx.Commit(ctx)
	}
	// Use the normal story channel, not generic NPC encounter membership.
	// Only the reviewed canonical name enters the public history.
	return recordRuling(ctx, tx, campaign, "gm_named_introduction", map[string]string{}, "The GM introduces "+choice.Name+".")
}
