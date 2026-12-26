package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// PreviewPactBlade prepares the exact owned actor's native conjure/dismiss
// action. It is intentionally not an adapter for the default character.
func (e *Engine) PreviewPactBlade(ctx context.Context, campaign uuid.UUID, entry string) (*game.ActionPreview, error) {
	actor, named := ActorFromContext(ctx)
	_, touched := srd521.PactTouched(entry)
	if !named || actor == uuid.Nil || e.baseDB == nil || (entry != srd521.PactBladeEnd && !touched && !srd521.PactWeaponOption(entry)) {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaign)
	if err != nil {
		return nil, err
	}
	if pc.ID != actor {
		return nil, ErrActionRefresh
	}
	intent := game.ActionIntent{ActorID: actor, Kind: srd521.FeaturePactOfTheBlade, EntryID: entry}
	plan, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	return plan.Preview, nil
}
