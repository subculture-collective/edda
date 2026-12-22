package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// PreviewAdvancement previews one level with its HP and class choices for the
// terminal.
func (e *Engine) PreviewAdvancement(ctx context.Context, campaign uuid.UUID, choice string) (*game.ActionPreview, error) {
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice})
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}
