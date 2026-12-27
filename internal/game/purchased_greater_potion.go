package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const DrinkGreaterPotionSuffix = ":drink-greater-potion"

type GreaterPotionPlan struct {
	Updated time.Time
}

func prepareGreaterPotion(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, raw string, lock bool) (*StoredAction, error) {
	p := result.Preview
	p.Reason = "Choose a verified purchased Greater Potion of Healing in your accessible carried inventory."
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil || id.String() != raw || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: id.String() + DrinkGreaterPotionSuffix}) || pc.Status != "active" || pc.UserID == uuid.Nil || pc.UserID != c.CreatedBy || pc.CurrentLocationID == nil {
		return result, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() || pc.HP <= 0 {
		p.Reason = "Only a conscious character can drink their own potion."
		return result, nil
	}
	if reason := srd521.NoHealing(pc.Stats); reason != "" {
		p.Reason = reason + " No potion is consumed."
		return result, nil
	}
	if pc.HP >= pc.MaxHP {
		p.Reason = "You are already at maximum Hit Points; no potion is consumed."
		return result, nil
	}

	gear, err := readGear(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	reason, err := BackpackItemReason(gear, id)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return result, nil
	}
	transport, err := ReadTransports(ctx, db, c.ID, lock)
	if err != nil {
		return nil, err
	}
	if carrierOf(transport, id) != nil {
		return result, nil
	}

	sqlLock := ""
	if lock {
		sqlLock = " FOR UPDATE"
	}
	var properties []byte
	var updated time.Time
	err = db.QueryRow(ctx, `SELECT properties,updated_at FROM items
  WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1
  AND NOT equipped AND item_type='consumable' AND rarity='uncommon'`+sqlLock, id, c.ID, pc.ID).Scan(&properties, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	valid, err := verifyGreaterPotionTrade(ctx, db, c.ID, pc.ID, id, properties)
	if err != nil {
		return nil, err
	}
	if !valid {
		return result, nil
	}
	snapshot, err := json.Marshal([]any{p.ExpectedRevision, id, properties, updated, pc.CurrentLocationID, pc.HP, pc.MaxHP})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("purchased-greater-potion-v1:%x", sha256.Sum256(snapshot))
	result.Item = &ItemPlan{ItemID: id, Properties: properties, Quantity: 1, Bonus: true, GreaterPotion: &GreaterPotionPlan{Updated: updated}}
	p.Available, p.Reason = true, ""
	p.SourceIDs = []string{srd521.GreaterPotionIdentity}
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: "item:" + id.String(), Amount: 1}}
	p.Options = []string{"Outside encounters only: drink your purchased Greater Potion of Healing as a Bonus Action. Roll 4d4 + 4, cap the healing at maximum Hit Points, and consume the potion."}
	return result, nil
}

type greaterPotionPurchase struct {
	receipt uuid.UUID
	price   int64
}

func readGreaterPotionPurchase(raw []byte) (greaterPotionPurchase, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 2 {
		return greaterPotionPurchase{}, false
	}
	var identity string
	var acquisition struct {
		Kind    string `json:"kind"`
		Receipt string `json:"receipt"`
		Price   int64  `json:"price_cp"`
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(fields["srd521_item"], &identity) != nil || identity != srd521.GreaterPotionIdentity ||
		json.Unmarshal(fields["srd521_acquisition"], &keys) != nil || len(keys) != 3 ||
		json.Unmarshal(fields["srd521_acquisition"], &acquisition) != nil || acquisition.Kind != "purchase" ||
		acquisition.Price <= 0 || acquisition.Price > srd521.MaxCoinPriceCP {
		return greaterPotionPurchase{}, false
	}
	id, err := uuid.Parse(acquisition.Receipt)
	return greaterPotionPurchase{id, acquisition.Price}, err == nil && id != uuid.Nil && id.String() == acquisition.Receipt
}
func verifyGreaterPotionTrade(ctx context.Context, db statedb.DBTX, campaign, actor, id uuid.UUID, raw []byte) (bool, error) {
	p, ok := readGreaterPotionPurchase(raw)
	if !ok {
		return false, nil
	}
	var operands []byte
	err := db.QueryRow(ctx, `SELECT operands FROM srd521_coin_receipts WHERE action_id=$1 AND campaign_id=$2 AND character_id=$3 AND kind=$4`, p.receipt, campaign, actor, srd521.TradeBuy).Scan(&operands)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var receipt struct {
		Rules   string          `json:"rules_version"`
		Intent  ActionIntent    `json:"intent"`
		Granted uuid.UUID       `json:"granted_item_id"`
		Price   int64           `json:"price_cp"`
		Records []EconomyRecord `json:"records"`
	}
	if json.Unmarshal(operands, &receipt) != nil || receipt.Rules != "srd-5.2.1" || receipt.Intent.ActorID != actor ||
		receipt.Intent.Kind != srd521.TradeBuy || receipt.Granted != id || receipt.Price != p.price || len(receipt.Records) != 2 {
		return false, nil
	}
	offer, policy := receipt.Records[0], receipt.Records[1]
	var facts OfferFacts
	return offer.Kind == RecordOffer && offer.ID != uuid.Nil && offer.ID.String() == receipt.Intent.EntryID && policy.Kind == RecordMagicPolicy && policy.ID != uuid.Nil &&
		json.Unmarshal(offer.Facts, &facts) == nil && facts.LocationID != uuid.Nil && facts.Direction == srd521.OfferSells &&
		facts.Identity == srd521.GreaterPotionIdentity && facts.Base == "" && facts.PriceCP == p.price, nil
}
