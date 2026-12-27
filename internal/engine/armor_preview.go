package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func (e *Engine) PreviewArmor(ctx context.Context, campaign, id uuid.UUID, remove bool) (*game.ActionPreview, error) {
	kind := srd521.EquipmentEquip
	if remove {
		kind = srd521.EquipmentRemove
	}
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: kind, EntryID: id.String()})
	if err != nil {
		return nil, err
	}
	return a.Preview, nil
}
