package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var economyLabels = map[string]string{
	srd521.CoinPayment:     "Coin payment",
	srd521.TradeBuy:        "Equipment purchase",
	srd521.TradeSell:       "Sale",
	srd521.LifestyleChoose: "Lifestyle expense",
	srd521.ProvisionBuy:    "Food, Drink, and Lodging",
}

// confirmEconomy commits one prepared coin action in the confirmation
// transaction: the coin counts, the used GM records, any lifestyle choice or
// item transfer, and the private operands. The caller then writes the public
// history. Each write checks that the row is still as it was prepared, so any
// failure rolls the whole action back.
func confirmEconomy(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, prepared *game.StoredAction, request PreparedAction) (*srd521.EconomyReceipt, error) {
	plan := prepared.Economy
	if plan == nil {
		return nil, ErrActionRefresh
	}
	var sale *game.EconomySale
	if request.Intent.Kind == srd521.TradeSell {
		if sale = plan.Sale(request.TargetID); sale == nil {
			return nil, ErrActionRefresh
		}
	}
	once := func(sql string, args ...any) error {
		tag, err := tx.Exec(ctx, sql, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
		return nil
	}
	operands := map[string]any{"rules_version": "srd-5.2.1", "intent": request.Intent, "price_cp": plan.PriceCP, "records": plan.Records}
	if plan.Holding != nil {
		written, err := game.WriteCoinHolding(ctx, tx, campaignID, actorID, plan.Holding, *plan.After)
		if err != nil {
			return nil, err
		}
		if !written {
			return nil, ErrActionRefresh
		}
		operands["coin_record_item_id"], operands["tender"] = plan.Holding.ItemID, plan.Tender
		operands["holding_before"], operands["holding_after"] = plan.Holding.Coins, *plan.After
	}
	for _, id := range plan.Consume {
		if err := once(`UPDATE srd521_economy_records SET status='used',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND status='open'`, id, campaignID); err != nil {
			return nil, err
		}
	}
	if plan.Choice != nil {
		record, err := insertEconomyRecord(ctx, tx, campaignID, &actorID, game.RecordLifestyleChoice, plan.Choice.PeriodID.String(), plan.Choice)
		if err != nil {
			return nil, err
		}
		operands["lifestyle_choice"] = record
	}
	if plan.Grant != nil {
		// The identity alone enables nothing: no resolver reads srd521_item.
		properties, err := json.Marshal(map[string]any{
			"srd521_item":        plan.Grant.Identity,
			"srd521_acquisition": map[string]any{"kind": "purchase", "receipt": request.ActionID, "price_cp": plan.PriceCP},
		})
		if err != nil {
			return nil, err
		}
		var itemID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,$4,'common',false,1,$5) RETURNING id`, campaignID, actorID, plan.Grant.Name, plan.Grant.ItemType(), properties).Scan(&itemID); err != nil {
			return nil, fmt.Errorf("grant bought item: %w", err)
		}
		operands["granted_item_id"] = itemID
	}
	if sale != nil {
		// One unit leaves the seller. The last one keeps its record, unowned.
		change := `quantity=quantity-1`
		if sale.Quantity == 1 {
			change = `player_character_id=NULL`
		}
		if err := once(`UPDATE items SET `+change+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND NOT equipped AND properties=$5::jsonb`, sale.ItemID, campaignID, actorID, sale.Quantity, sale.Properties); err != nil {
			return nil, err
		}
		operands["sold_item_id"], operands["sold_item_properties"] = sale.ItemID, json.RawMessage(sale.Properties)
	}
	encoded, err := json.Marshal(operands)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO srd521_coin_receipts(action_id,campaign_id,character_id,kind,operands) VALUES($1,$2,$3,$4,$5)`, request.ActionID, campaignID, actorID, request.Intent.Kind, encoded); err != nil {
		return nil, err
	}
	receipt := plan.Receipt
	return &receipt, nil
}
