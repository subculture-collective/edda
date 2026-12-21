package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) PreviewDrinkGreaterPotion(ctx context.Context, campaign, item uuid.UUID) (*game.ActionPreview, error) {
	actor, ok := ActorFromContext(ctx)
	if !ok || actor == uuid.Nil || item == uuid.Nil {
		return nil, ErrActionRefresh
	}
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{ActorID: actor, Kind: srd521.ItemUse, EntryID: item.String() + game.DrinkGreaterPotionSuffix})
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}

func confirmGreaterPotion(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, dice srd521.Dice) (*srd521.ItemReceipt, error) {
	plan := prepared.Item
	if prepared.Encounter != nil && prepared.Encounter.Status == "active" {
		return nil, ErrActionRefresh
	}
	healDice, err := beaconDice(ctx, tx, campaign, pc.ID, prepared.Clock, dice)
	if err != nil {
		return nil, err
	}
	healed, err := srd521.ResolveGreaterPotionSelf(pc.HP, pc.MaxHP, healDice)
	if err != nil {
		return nil, err
	}
	if err = guarded(ctx, tx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp()
   WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 AND NOT equipped
   AND item_type='consumable' AND rarity='uncommon' AND properties=$4::jsonb AND updated_at=$5`, plan.ItemID, campaign, pc.ID, plan.Properties, plan.GreaterPotion.Updated); err != nil {
		return nil, err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp()
   WHERE id=$2 AND campaign_id=$3 AND hp=$4 AND max_hp=$5`, healed.After, pc.ID, campaign, healed.Before, pc.MaxHP); err != nil {
		return nil, err
	}
	return &srd521.ItemReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.ItemUse, Item: srd521.GreaterPotionName,
		Action: "bonus", TimeBefore: prepared.Clock, TimeAfter: prepared.Clock, SourceIDs: []string{srd521.GreaterPotionIdentity},
		GreaterPotion: healed, Reason: fmt.Sprintf("%s drinks a Greater Potion of Healing: regains %d HP (%d to %d). One potion consumed.", pc.Name, healed.Healing, healed.Before, healed.After)}, nil
}
