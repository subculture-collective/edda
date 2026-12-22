package engine

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func (e *Engine) PreviewAdvancement(ctx context.Context, campaign uuid.UUID, choice string) (*game.ActionPreview, error) {
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice})
	if err != nil {
		return nil, err
	}
	sources := p.Preview.SourceIDs
	if p.Preview.Available && !slices.Contains(sources, "srd-5.2.1:content/character/multiclassing") &&
		!slices.Contains(sources, "srd-5.2.1:content/wizard/core-traits") &&
		!slices.Contains(sources, "srd-5.2.1:content/bard/core-traits") &&
		!slices.Contains(sources, "srd-5.2.1:content/cleric/core-traits") &&
		!slices.Contains(sources, "srd-5.2.1:content/sorcerer/core-traits") &&
		!slices.Contains(sources, "srd-5.2.1:content/warlock/core-traits") &&
		!slices.Contains(sources, "srd-5.2.1:content/fighter/core-traits") &&
		!slices.Contains(sources, "srd-5.2.1:content/monk/core-traits") &&
		!slices.Contains(sources, "srd-5.2.1:content/barbarian/core-traits") &&
		!slices.Contains(sources, "srd-5.2.1:content/rogue/core-traits") {
		p.Preview.Available, p.Preview.Options, p.Preview.SourceIDs = false, nil, nil
		p.Preview.Reason = "This terminal command supports only isolated Barbarian, Bard, Cleric, Fighter, Monk, Rogue, Sorcerer, Warlock, Wizard or multiclass advancement."
	}
	return p.Preview, nil
}
