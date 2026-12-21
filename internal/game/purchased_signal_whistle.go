package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const PurchasedSignalIdentity = "srd-5.2.1:content/items/signal-whistle/variant/standard"

func purchasedSignalPurchase(raw []byte) (uuid.UUID, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 2 {
		return uuid.Nil, false
	}
	var identity string
	var acquisition struct {
		Kind    string `json:"kind"`
		Receipt string `json:"receipt"`
		Price   int64  `json:"price_cp"`
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(fields["srd521_item"], &identity) != nil || identity != PurchasedSignalIdentity ||
		json.Unmarshal(fields["srd521_acquisition"], &keys) != nil || len(keys) != 3 ||
		json.Unmarshal(fields["srd521_acquisition"], &acquisition) != nil ||
		acquisition.Kind != "purchase" || acquisition.Price != 5 {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(acquisition.Receipt)
	return id, err == nil && id != uuid.Nil && id.String() == acquisition.Receipt
}

func purchasedSignalShape(raw []byte) bool {
	_, ok := purchasedSignalPurchase(raw)
	return ok
}

func preparePurchasedSignal(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, lock bool) (*StoredAction, error) {
	p, plan := result.Preview, result.Item
	revision := p.ExpectedRevision
	p.ExpectedRevision = ""
	p.Options, p.SourceIDs, p.Costs = []string{}, []string{}, []ActionCost{}
	p.Reason = "Choose your purchased Signal Whistle in accessible carried inventory."
	if pc.UserID == uuid.Nil || pc.UserID != c.CreatedBy || pc.CurrentLocationID == nil {
		return result, nil
	}
	purchase, ok := purchasedSignalPurchase(plan.Properties)
	if !ok {
		return result, nil
	}
	var raw []byte
	err := db.QueryRow(ctx, `SELECT operands FROM srd521_coin_receipts WHERE action_id=$1 AND campaign_id=$2 AND character_id=$3 AND kind=$4`,
		purchase, c.ID, pc.ID, srd521.TradeBuy).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	var receipt struct {
		Rules   string          `json:"rules_version"`
		Intent  ActionIntent    `json:"intent"`
		Granted uuid.UUID       `json:"granted_item_id"`
		Price   int64           `json:"price_cp"`
		Records []EconomyRecord `json:"records"`
	}
	if json.Unmarshal(raw, &receipt) != nil || receipt.Rules != "srd-5.2.1" || receipt.Intent.ActorID != pc.ID ||
		receipt.Intent.Kind != srd521.TradeBuy || receipt.Granted != plan.ItemID || receipt.Price != 5 || len(receipt.Records) != 1 {
		return result, nil
	}
	offer := receipt.Records[0]
	var facts OfferFacts
	if offer.Kind != RecordOffer || offer.ID == uuid.Nil || offer.ID.String() != receipt.Intent.EntryID ||
		json.Unmarshal(offer.Facts, &facts) != nil || facts.LocationID == uuid.Nil || facts.Direction != srd521.OfferSells ||
		facts.Identity != PurchasedSignalIdentity || facts.Base != "" || facts.PriceCP != 0 {
		return result, nil
	}
	transports, err := ReadTransports(ctx, db, c.ID, lock)
	if err != nil {
		return nil, err
	}
	if carrierOf(transports, plan.ItemID) != nil {
		return result, nil
	}
	gear, err := readGear(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	if reason, err := BackpackItemReason(gear, plan.ItemID); err != nil {
		return nil, err
	} else if reason != "" {
		p.Reason = reason
		return result, nil
	}
	// The canonical inventory row is not a legacy slug. The native item
	// encounter gate checks this plan against the actual Utilize action budget.
	plan.Encounter = true
	p.Available, p.Reason, p.ExpectedRevision = true, "", revision
	p.CostStatus = "none"
	p.Options = []string{fmt.Sprintf("Blow your Signal Whistle: its sound can carry up to %d feet. No listener is assumed and nothing is consumed.", srd521.SignalWhistleFeet)}
	p.SourceIDs = []string{PurchasedSignalIdentity, "srd-5.2.1:content/rules-glossary/utilize"}
	p.Costs = []ActionCost{{ResourceID: "utilize-action", Amount: 1}}
	return result, nil
}
