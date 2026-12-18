package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var transportLabels = map[string]string{
	srd521.AnimalLoad:   "Pack load",
	srd521.VehicleHitch: "Drawn vehicle hitch",
}

// confirmTransport commits one prepared pack load or hitch with its derived
// totals, only while the instance is still at the prepared revision. The caller
// then writes the public history.
func confirmTransport(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, prepared *game.StoredAction) (*srd521.TransportReceipt, error) {
	plan := prepared.Load
	if plan == nil {
		return nil, ErrActionRefresh
	}
	state := plan.Target.State
	state.Arrangement = plan.After
	saved, err := game.SaveTransport(ctx, tx, campaignID, plan.Target, state)
	if err != nil {
		return nil, err
	}
	if !saved {
		return nil, ErrActionRefresh
	}
	receipt := plan.Receipt
	return &receipt, nil
}

// PreviewTransportAction prepares one load, hitch or unload of the acting
// character for the TUI. Preparation never writes.
func (e *Engine) PreviewTransportAction(ctx context.Context, campaignID uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	if e.baseDB == nil || (!srd521.IsTransport(intent.Kind) && intent.Kind != srd521.BackpackStore) {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	intent.ActorID = pc.ID
	prepared, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// TransportState reads the acting character's animals, drawn vehicles and
// vessels for the TUI. It is nil when there are none.
func (e *Engine) TransportState(ctx context.Context, campaignID uuid.UUID) (*srd521.SheetTransports, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	_, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return game.ReadSheetTransports(ctx, e.baseDB, campaignID, pc.ID)
}
