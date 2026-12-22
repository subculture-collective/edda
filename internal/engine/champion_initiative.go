package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// PreviewChampionInitiative exposes the existing confirmed encounter start
// to the trusted terminal for the acting isolated Champion only.
func (e *Engine) PreviewChampionInitiative(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	intent := game.ActionIntent{ActorID: pc.ID, Kind: combat.EncounterStart}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.HasRemarkableAthlete(sheet) {
		return &game.ActionPreview{Intent: intent, Reason: "Champion Initiative is unavailable: no qualified isolated Champion is acting."}, nil
	}
	p, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}

// PreviewUnarmed prepares an Unarmed Strike that deals damage. knockOut chooses
// to knock the target out instead of killing it.
func (e *Engine) PreviewUnarmed(ctx context.Context, campaignID uuid.UUID, knockOut bool) (*game.ActionPreview, error) {
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	intent := game.ActionIntent{ActorID: pc.ID, Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage}
	if knockOut {
		intent.EntryID += "+" + srd521.KnockOutOption
	}
	p, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}
