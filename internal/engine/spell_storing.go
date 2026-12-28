package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// storeSpell puts the spell of a cast into the item that takes it, and uses up what the
// spell needs.
func storeSpell(ctx context.Context, tx pgx.Tx, campaignID, actor uuid.UUID, plan *game.CohortPlan, sheet *srd521.CharacterSheet, r *srd521.CohortCastReceipt) error {
	into := plan.Into
	stored, err := srd521.Store(into.Item.Record.ItemFacts, into.Spell, r.SlotLevel, sheet)
	if err != nil {
		return ErrActionRefresh
	}
	if err := setItemProperties(ctx, tx, campaignID, actor, into.Item.ID, map[string]any{srd521.ItemStoredKey: stored}); err != nil {
		return err
	}
	if plan.Material != nil && into.Spell.ComponentNeed().Consumed {
		if err := consumeMaterial(ctx, tx, campaignID, actor, plan.Material); err != nil {
			return err
		}
	}
	if into.Copper {
		after := plan.Holding.Coins
		after.CP -= srd521.GentleReposeCopper
		written, err := game.WriteCoinHolding(ctx, tx, campaignID, actor, plan.Holding, after)
		if err != nil {
			return err
		}
		if !written {
			return ErrActionRefresh
		}
	}
	id := into.Item.Record.ID
	r.SourceIDs = append(r.SourceIDs, srd521.SpellStoreSource(id))
	r.Results = append(r.Results, srd521.CohortResult{TargetID: into.Item.ID.String(), Target: "The " + srd521.SpellStoreLabel(id), Outcome: "takes the spell, which has no effect now; " + srd521.StoredText(id, stored)})
	return nil
}
