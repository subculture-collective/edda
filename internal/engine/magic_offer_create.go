package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// OpenBasicPotionOffer creates one native magic offer for the exact basic
// Potion of Healing variant. It never replaces an existing offer or sets a
// price for the owner.
func (e *Engine) OpenBasicPotionOffer(ctx context.Context, campaign, owner, actor uuid.UUID, facts game.OfferFacts) (uuid.UUID, error) {
	if campaign == uuid.Nil || owner == uuid.Nil || actor == uuid.Nil || facts.LocationID == uuid.Nil {
		return uuid.Nil, ErrRulingNotFound
	}
	if facts.Identity != srd521.HealingPotionIdentity || facts.Base != "" {
		return uuid.Nil, RulingRefusal{Reason: "choose the catalogue's basic Potion of Healing with no base equipment"}
	}
	subject, err := basicMagicOfferSubject(facts.LocationID, facts.Direction, facts.Identity)
	if err != nil {
		return uuid.Nil, err
	}

	record, err := e.openEconomyRecord(ctx, campaign, owner, game.RecordOffer, func(tx pgx.Tx) (*uuid.UUID, string, any, error) {
		if err := lockBasicMagicOfferScene(ctx, tx, campaign, owner, actor, facts.LocationID); err != nil {
			return nil, "", nil, err
		}
		policies, err := game.OpenRecords(ctx, tx, campaign, game.RecordMagicPolicy, true)
		if err != nil {
			return nil, "", nil, err
		}
		if len(policies) == 0 {
			return nil, "", nil, conflict("Turn the magic-item trade policy on before offering a magic item.")
		}
		if facts.PriceCP <= 0 || facts.PriceCP > srd521.MaxCoinPriceCP {
			return nil, "", nil, RulingRefusal{Reason: "A magic-item offer needs your price_cp, a positive whole number of Copper Pieces. No rarity value is applied for you."}
		}
		return nil, subject, facts, nil
	})
	if err != nil {
		return uuid.Nil, err
	}
	return record.ID, nil
}
