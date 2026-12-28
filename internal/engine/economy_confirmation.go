package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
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
	srd521.ShipRepair:      "Ship repair",
	srd521.CraftStart:      "Crafting project",
	srd521.SpellbookCopy:   "Copy a spell",
}

// confirmEconomy commits one prepared coin action in the confirmation
// transaction: the coin counts, the used GM records, any lifestyle choice, item
// transfer, ship repair, crafting project or copied scroll, and the private operands. The caller then writes the
// public history. Each write checks that the row is still as it was prepared,
// so any failure rolls the whole action back.
func confirmEconomy(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, request PreparedAction, dice srd521.Dice) (*srd521.EconomyReceipt, error) {
	actorID, plan := pc.ID, prepared.Economy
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
	if plan.Deckhand != nil {
		operands["deckhand_agreement"] = plan.Deckhand
	}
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
		record, err := game.OpenEconomyRecord(ctx, tx, campaignID, &actorID, game.RecordLifestyleChoice, plan.Choice.PeriodID.String(), plan.Choice)
		if err != nil {
			return nil, err
		}
		operands["lifestyle_choice"] = record
	}
	if plan.Grant != nil {
		// The inventory owner validates purchased packs before unpacking.
		members := map[string]any{
			"srd521_item":        plan.Grant.Identity,
			"srd521_acquisition": map[string]any{"kind": "purchase", "receipt": request.ActionID, "price_cp": plan.PriceCP},
		}
		if plan.Grant.Component != "" {
			// A spell looks for its component by these two.
			delete(members, "srd521_item")
			members["srd521_id"], members["value_gp"] = plan.Grant.Component, plan.Grant.WorthGP
		}
		if plan.Grant.AmmunitionPieces > 0 {
			members[game.AmmunitionUnitKey] = "piece"
			operands["ammunition_pieces"] = plan.Grant.AmmunitionPieces
		}
		if plan.Grant.Base != "" {
			members["srd521_base"] = plan.Grant.Base
		}
		if listing, err := srd521.MagicListingFor(plan.Grant.Identity); err == nil && plan.Grant.RollsType != "" {
			rolled, err := listing.RollType(dice)
			if err != nil {
				return nil, err
			}
			maps.Copy(members, rolled)
		}
		properties, err := json.Marshal(members)
		if err != nil {
			return nil, err
		}
		if item, ok := srd521.ReadMagicItem(properties); ok && (plan.Grant.RollsType != "" || plan.Grant.AmmunitionPieces > 0) {
			plan.Grant.Name, plan.Receipt.Item = item.Name, item.Name
			plan.Narrative += fmt.Sprintf(" It is recorded as %s.", item.Name)
		}
		var itemID uuid.UUID
		if err := tx.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,$4,$5,false,$6,$7) RETURNING id`, campaignID, actorID, plan.Grant.Name, plan.Grant.ItemType, plan.Grant.Rarity, max(1, plan.Grant.AmmunitionPieces), properties).Scan(&itemID); err != nil {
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
	if plan.Repair != nil {
		expired, err := commitRepair(ctx, tx, campaignID, pc, plan)
		if err != nil {
			return nil, err
		}
		plan.Receipt.Repair.Expired = expired
		if expired != "" {
			plan.Narrative += " " + expired + " expired."
		}
		operands["vessel_id"], operands["vessel_before"], operands["vessel_after"] = plan.Repair.Vessel.ID, plan.Repair.Vessel.State, plan.Repair.After
	}
	if plan.Craft != nil {
		projectID, err := confirmCraftStart(ctx, tx, campaignID, actorID, plan.Craft)
		if err != nil {
			return nil, err
		}
		operands["crafting_project_id"], operands["crafting_descriptor"], operands["crafting_rulings"] = projectID, plan.Craft.Descriptor, plan.Craft.Rulings
		if plan.Craft.IncorporatedPlate != uuid.Nil {
			operands["incorporated_plate_id"] = plan.Craft.IncorporatedPlate
		}
	}
	if plan.Copy != nil {
		if err := commitSpellbookCopy(ctx, tx, campaignID, pc, plan, dice); err != nil {
			return nil, err
		}
		operands["scroll_item_id"], operands["scroll_properties"] = plan.Copy.Item.ID, json.RawMessage(plan.Copy.Item.Properties)
	}
	if plan.Book != nil {
		if err := commitBookWork(ctx, tx, campaignID, pc, plan); err != nil {
			return nil, err
		}
		operands["book_item_id"], operands["book_properties"] = plan.Book.Item.ID, json.RawMessage(plan.Book.Item.Properties)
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

// commitRepair restores the vessel's Hit Points and advances the campaign
// clock once by the repair time. Durable expiries keep their absolute seconds;
// the payer's concentration that ended meanwhile is removed, as travel does,
// and its name is returned.
func commitRepair(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.EconomyPlan) (string, error) {
	repair := plan.Repair
	saved, err := game.SaveTransport(ctx, tx, campaignID, repair.Vessel, repair.After)
	if err != nil {
		return "", err
	}
	if !saved {
		return "", ErrActionRefresh
	}
	after := plan.Receipt.Repair.TimeAfter
	if err := saveSpellClock(ctx, tx, campaignID, after); err != nil {
		return "", err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return "", err
	}
	return expireConcentration(ctx, tx, campaignID, pc, &envelope.Build, after)
}

// expireConcentration ends the payer's Concentration when its spell ran out
// before the clock reached after, and returns the spell's name.
func expireConcentration(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, after int) (string, error) {
	casting := build.Casting
	if casting == nil || casting.Concentration == nil || casting.Concentration.ExpiresAt > after {
		return "", nil
	}
	expired := srd521.ConcentrationLabel(casting.Concentration.Spell)
	casting.Concentration = nil
	return expired, saveCaster(ctx, tx, campaignID, pc.ID, build, pc.HP)
}
