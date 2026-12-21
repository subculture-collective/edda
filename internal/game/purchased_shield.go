package game

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// verifyPurchasedShield binds the owned canonical row to what native TradeBuy
// actually granted. Neither a display name nor item acquisition JSON is authority.
func verifyPurchasedShield(ctx context.Context, db statedb.DBTX, campaign, actor, item uuid.UUID, raw []byte) (bool, error) {
	listing, err := srd521.EquipmentListingFor(srd521.ShieldIdentity)
	if err != nil {
		return false, err
	}
	var record struct {
		Identity    string          `json:"srd521_item"`
		Acquisition json.RawMessage `json:"srd521_acquisition"`
	}
	var purchase struct {
		Kind    string `json:"kind"`
		Receipt string `json:"receipt"`
		Price   int64  `json:"price_cp"`
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &record) != nil || record.Identity != srd521.ShieldIdentity ||
		json.Unmarshal(record.Acquisition, &fields) != nil || len(fields) != 3 ||
		json.Unmarshal(record.Acquisition, &purchase) != nil || purchase.Kind != "purchase" ||
		purchase.Price <= 0 || purchase.Price != listing.PriceCP {
		return false, nil
	}
	id, err := uuid.Parse(purchase.Receipt)
	if err != nil || id == uuid.Nil || id.String() != purchase.Receipt {
		return false, nil
	}
	var operands []byte
	err = db.QueryRow(ctx, `SELECT operands FROM srd521_coin_receipts WHERE action_id=$1 AND campaign_id=$2 AND character_id=$3 AND kind=$4`,
		id, campaign, actor, srd521.TradeBuy).Scan(&operands)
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
	if json.Unmarshal(operands, &receipt) != nil || receipt.Rules != "srd-5.2.1" ||
		receipt.Intent.Kind != srd521.TradeBuy || receipt.Intent.ActorID != actor ||
		receipt.Granted != item || receipt.Price != listing.PriceCP || len(receipt.Records) != 1 {
		return false, nil
	}
	tender := receipt.Intent.Coins
	if tender == nil || !tender.Received.IsZero() {
		return false, nil
	}
	paid, err := tender.Paid.ValueCP()
	if err != nil {
		return false, nil
	}
	change, err := tender.Change.ValueCP()
	if err != nil || paid-change != listing.PriceCP {
		return false, nil
	}
	offer := receipt.Records[0]
	var facts OfferFacts
	return offer.Kind == RecordOffer && offer.CharacterID == nil && offer.ID != uuid.Nil &&
		offer.ID.String() == receipt.Intent.EntryID && json.Unmarshal(offer.Facts, &facts) == nil &&
		facts.LocationID != uuid.Nil && facts.Direction == srd521.OfferSells &&
		facts.Identity == srd521.ShieldIdentity && facts.Base == "" && facts.PriceCP == 0, nil
}
