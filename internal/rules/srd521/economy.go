package srd521

import (
	"slices"
)

// The economy action kinds. Each is one confirmed action on a character's one
// coin holding.
const (
	CoinPayment     = "coin-payment"
	TradeBuy        = "trade-buy"
	TradeSell       = "trade-sell"
	LifestyleChoose = "lifestyle-choose"
	ProvisionBuy    = "provision-buy"
	ShipRepair      = "ship-repair"
	// CraftStart (crafting.go) pays a project's cost once, and SpellbookCopy
	// (spellbook_copy.go) for a spell copied from a scroll.
)

// IsEconomy reports whether kind moves or records coins.
func IsEconomy(kind string) bool {
	return slices.Contains([]string{CoinPayment, TradeBuy, TradeSell, LifestyleChoose, ProvisionBuy, ShipRepair, CraftStart, SpellbookCopy}, kind)
}

// CoinCostStatus marks a preview whose only cost is the coins it names.
const CoinCostStatus = "coins"

// EconomyReceipt is the public history of one confirmed economy action. It
// holds no coin holding, tendered coins, GM record or GM-set price; the private
// operands are saved apart from it.
type EconomyReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	Reason       string `json:"reason"`
	// Item names a bought or sold catalogue item, or a food, drink or lodging
	// row. A valuable is not named.
	Item     string `json:"item,omitempty"`
	Quantity int    `json:"quantity,omitempty"`
	// Included marks a purchase the GM recorded as part of a lifestyle. PeriodID
	// and MarkID name that period and mark.
	Included bool   `json:"included,omitempty"`
	PeriodID string `json:"period_id,omitempty"`
	MarkID   string `json:"mark_id,omitempty"`
	// Repair is the paid berthed repair of one vessel.
	Repair *VesselRepair `json:"repair,omitempty"`
	// Copy is a scroll's spell copied, or not, into a spellbook.
	Copy *SpellbookCopyReceipt `json:"copy,omitempty"`
	// Book is a Wizard's finished work with a book.
	Book      *BookWorkReceipt `json:"book,omitempty"`
	SourceIDs []string         `json:"source_ids"`
}

// CoinPurse is the owner's view of the character's coin holding.
type CoinPurse struct {
	Coins             Coins `json:"coins"`
	ValueCP           int64 `json:"value_cp"`
	Count             int64 `json:"count"`
	WeightNumerator   int64 `json:"weight_pounds_numerator"`
	WeightDenominator int64 `json:"weight_pounds_denominator"`
}

// NewCoinPurse derives the worth and exact weight of a holding.
func NewCoinPurse(coins Coins) (*CoinPurse, error) {
	value, err := coins.ValueCP()
	if err != nil {
		return nil, err
	}
	numerator, denominator := coins.WeightPounds()
	return &CoinPurse{Coins: coins, ValueCP: value, Count: coins.Total(), WeightNumerator: numerator, WeightDenominator: denominator}, nil
}

// PendingCharge is the open GM charge the character can pay.
type PendingCharge struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	PriceCP int64  `json:"price_cp"`
	// Story is set when the storyteller named the price in the story.
	Story bool `json:"story,omitempty"`
}

// SheetEconomy is the owner-only coin state on the character sheet.
type SheetEconomy struct {
	// Purse is nil when the character has no single readable coin record;
	// PurseUnavailable says why.
	Purse            *CoinPurse      `json:"purse,omitempty"`
	PurseUnavailable string          `json:"purse_unavailable,omitempty"`
	Charge           *PendingCharge  `json:"charge,omitempty"`
	Offers           []SheetOffer    `json:"offers,omitempty"`
	Lifestyle        *SheetLifestyle `json:"lifestyle,omitempty"`
	// Provisions is the Food, Drink, and Lodging table, listed when the
	// character has a coin holding.
	Provisions []Provision `json:"provisions,omitempty"`
}
