package engine

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
)

func (e *Engine) PreviewAdvancement(ctx context.Context, campaign uuid.UUID, choice string) (*game.ActionPreview, error) {
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice})
	if err != nil {
		return nil, err
	}
	if p.Preview.Available && !slices.Contains(p.Preview.SourceIDs, "srd-5.2.1:content/character/multiclassing") {
		p.Preview.Available, p.Preview.Options, p.Preview.SourceIDs = false, nil, nil
		p.Preview.Reason = "This terminal command supports only isolated multiclass advancement."
	}
	return p.Preview, nil
}
