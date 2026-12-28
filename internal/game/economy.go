package game

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Coin actions share one preparation and one confirmation path (#275). Each
// takes its price from an authoritative source: a GM charge, a catalogue
// listing, a GM-recorded value or a source table row. The client names only the
// exact coins. Preparation reads the actor's own holding and writes nothing.

// EconomySale is one owned item a sale could take.
type EconomySale struct {
	ItemID     uuid.UUID
	Name       string
	Quantity   int
	Properties []byte
	// Reason says why this item cannot be sold.
	Reason string
}

// EconomyPlan is everything a confirmation commits.
type EconomyPlan struct {
	Deckhand *PaidDeckhandAgreement `json:",omitempty"`
	// Holding and After are set only when coins move.
	Holding *CoinHolding
	After   *srd521.Coins
	PriceCP int64
	Tender  srd521.CoinTender
	// Consume lists the GM records this action uses up.
	Consume []uuid.UUID
	// Choice is a lifestyle choice to record.
	Choice *LifestyleChoiceFacts
	// Grant is a bought item, and Sales the items a sale may take from.
	Grant *ItemGrant
	Sales []EconomySale
	// Repair is the vessel a paid repair restores.
	Repair *RepairPlan
	// Copy is the scroll whose spell a Wizard copies.
	Copy *SpellbookCopyPlan
	// Book is a Wizard's work with a book.
	Book *BookWorkPlan
	// Craft is the project a paid start opens.
	Craft *CraftStartPlan
	// Receipt and Narrative are the public history.
	Receipt   srd521.EconomyReceipt
	Narrative string
	// Records are the GM facts the price and permission came from.
	Records []EconomyRecord
}

// ItemGrant is the one inventory record a purchase creates.
type ItemGrant struct {
	AmmunitionPieces int
	// RollsType is what the purchase rolls about a magic item, such as its damage type.
	RollsType string
	Identity  string
	Base      string
	Name      string
	ItemType  string
	Rarity    string
	// Component and WorthGP are set for a priced spell component: the ID its
	// spells look for, and its worth.
	Component string
	WorthGP   int
}

// RepairPlan is the vessel, as prepared, and its state after one repair.
type RepairPlan struct {
	Vessel Transport
	After  TransportState
}

// Sale returns the sellable item with this ID, or nil.
func (p *EconomyPlan) Sale(id uuid.UUID) *EconomySale {
	if p == nil {
		return nil
	}
	for i := range p.Sales {
		if p.Sales[i].ItemID == id && p.Sales[i].Reason == "" {
			return &p.Sales[i]
		}
	}
	return nil
}

const (
	nameCoinsReason    = "Name the exact coins to hand over, and any coins returned as change. No denomination is exchanged for another."
	nameReceivedReason = "Name the exact coins you receive."
	noChargeReason     = "No open GM charge matches this payment."
	noOfferReason      = "No current GM offer matches this trade."
	noPeriodReason     = "No GM-recorded lifestyle period is open."
	paidPeriodReason   = "This period's lifestyle is already recorded. The source states no change or refund."
)

// economyPreparation collects one preview. refuse sets the reason and keeps
// whatever the options already say about the price and holding.
type economyPreparation struct {
	database statedb.DBTX
	campaign domain.Campaign
	pc       domain.PlayerCharacter
	intent   ActionIntent
	lock     bool
	preview  *ActionPreview
	plan     *EconomyPlan
}

func (e *economyPreparation) refuse(reason string) error {
	e.preview.Reason = reason
	return nil
}

func (e *economyPreparation) say(format string, args ...any) {
	e.preview.Options = append(e.preview.Options, fmt.Sprintf(format, args...))
}

// purse reads and describes the actor's own holding.
func (e *economyPreparation) purse(ctx context.Context) (*CoinHolding, string, error) {
	holding, reason, err := ReadCoinHolding(ctx, e.database, e.campaign.ID, e.pc.ID, e.lock)
	if err != nil || holding == nil {
		return nil, reason, err
	}
	purse, err := srd521.NewCoinPurse(holding.Coins)
	if err != nil {
		return nil, "", err
	}
	e.say("You hold %s: worth %s; %d coins weighing %s.", holding.Coins, srd521.FormatCoinValue(purse.ValueCP), purse.Count, FormatPounds(purse.WeightNumerator, purse.WeightDenominator))
	return holding, "", nil
}

// FormatPounds writes an exact fraction of a pound.
func FormatPounds(numerator, denominator int64) string {
	if denominator == 1 {
		return fmt.Sprintf("%d lb.", numerator)
	}
	return fmt.Sprintf("%d/%d lb.", numerator, denominator)
}

func (e *economyPreparation) tender() srd521.CoinTender {
	if e.intent.Coins == nil {
		return srd521.CoinTender{}
	}
	return *e.intent.Coins
}

// suggest names the coins of a preview that named none. The preview returns
// them, and a confirmation has to name them.
func (e *economyPreparation) suggest(tender srd521.CoinTender) {
	e.intent.Coins, e.preview.Intent.Coins = &tender, &tender
}

// suggests reports whether this is a preview that leaves the coins to Edda.
func (e *economyPreparation) suggests() bool { return e.intent.Coins == nil && !e.lock }

// pay plans one exact payment of the price from the actor's holding.
func (e *economyPreparation) pay(ctx context.Context, price int64) (bool, error) {
	holding, reason, err := e.purse(ctx)
	if err != nil {
		return false, err
	}
	if holding == nil {
		return false, e.refuse(reason)
	}
	if e.suggests() {
		paid, change, enough := holding.Coins.SuggestPayment(price)
		if !enough {
			return false, e.refuse(fmt.Sprintf("Your coins are worth less than the price of %s.", srd521.FormatCoinValue(price)))
		}
		e.suggest(srd521.CoinTender{Paid: paid, Change: change})
	}
	tender := e.tender()
	if !tender.Received.IsZero() {
		return false, e.refuse("A payment names coins handed over and change, not coins received.")
	}
	if tender.Paid.IsZero() && tender.Change.IsZero() {
		return false, e.refuse(nameCoinsReason)
	}
	after, err := holding.Coins.Pay(price, tender.Paid, tender.Change)
	if err != nil {
		return false, e.refuse("Cannot pay: " + err.Error() + ".")
	}
	e.say("Hand over %s; change returned: %s. You will then hold %s.", tender.Paid, tender.Change, after)
	e.plan.Holding, e.plan.After, e.plan.Tender, e.plan.PriceCP = holding, &after, tender, price
	return true, nil
}

// credit plans receiving exactly the named coins, worth the price.
func (e *economyPreparation) credit(ctx context.Context, price int64) (bool, error) {
	holding, reason, err := e.purse(ctx)
	if err != nil {
		return false, err
	}
	if holding == nil {
		return false, e.refuse(reason)
	}
	if e.suggests() {
		e.suggest(srd521.CoinTender{Received: srd521.CoinsWorth(price)})
	}
	tender := e.tender()
	if !tender.Paid.IsZero() || !tender.Change.IsZero() {
		return false, e.refuse("A sale names only the coins you receive.")
	}
	if tender.Received.IsZero() {
		return false, e.refuse(nameReceivedReason)
	}
	value, err := tender.Received.ValueCP()
	if err != nil {
		return false, e.refuse("Cannot receive: " + err.Error() + ".")
	}
	if value != price {
		return false, e.refuse(fmt.Sprintf("The coins received must be worth exactly %s; they are worth %s.", srd521.FormatCoinValue(price), srd521.FormatCoinValue(value)))
	}
	after, err := holding.Coins.Credit(tender.Received)
	if err != nil {
		return false, e.refuse("Cannot receive: " + err.Error() + ".")
	}
	e.say("Receive %s. You will then hold %s.", tender.Received, after)
	e.plan.Holding, e.plan.After, e.plan.Tender, e.plan.PriceCP = holding, &after, tender, price
	return true, nil
}

// free refuses coins on an action that charges nothing.
func (e *economyPreparation) free() bool {
	tender := e.tender()
	return tender.Paid.IsZero() && tender.Change.IsZero() && tender.Received.IsZero()
}

// prepareEconomy previews one coin action. It never rolls or writes.
func prepareEconomy(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	preview := &ActionPreview{Intent: intent, RulesVersion: campaign.RulesVersion, Targets: []ActionTarget{}, Options: []string{}, Costs: []ActionCost{}, SourceIDs: []string{srd521.CoinSourceID}, CostStatus: srd521.CoinCostStatus}
	result := &StoredAction{Preview: preview}
	e := &economyPreparation{database: database, campaign: campaign, pc: pc, intent: intent, lock: lock, preview: preview,
		plan: &EconomyPlan{Receipt: srd521.EconomyReceipt{RulesVersion: "srd-5.2.1", Kind: intent.Kind}}}
	switch {
	case pc.ID == uuid.Nil || intent.ActorID != pc.ID || pc.CampaignID != campaign.ID:
		return result, e.refuse("This character action is unavailable.")
	case campaign.RulesVersion != domain.RulesVersionSRD521:
		return result, e.refuse("Coin actions require an SRD 5.2.1 campaign.")
	case campaign.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.HP <= 0:
		return result, e.refuse("This character cannot prepare actions in its current state.")
	case intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Load != nil || intent.Craft != nil && intent.Kind != srd521.CraftStart || intent.Quantity != 0 && intent.Kind != srd521.ProvisionBuy && intent.Kind != srd521.ShipRepair:
		return result, e.refuse("Choose a supported coin action.")
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		return result, e.refuse("Coin actions during an encounter are not supported.")
	}
	switch intent.Kind {
	case srd521.CoinPayment:
		err = e.chargePayment(ctx)
	case srd521.LifestyleChoose:
		err = e.lifestyle(ctx)
	case srd521.ProvisionBuy:
		err = e.provision(ctx)
	case srd521.TradeBuy:
		err = e.purchase(ctx)
	case srd521.TradeSell:
		err = e.sale(ctx)
	case srd521.ShipRepair:
		err = e.repair(ctx)
	case srd521.CraftStart:
		err = e.craftStart(ctx)
	case srd521.SpellbookCopy:
		err = e.copySpell(ctx)
	default:
		return result, e.refuse("Choose a supported coin action.")
	}
	if err != nil {
		return nil, err
	}
	if preview.Reason != "" {
		return result, nil
	}
	// The revision binds the request to everything it was prepared from.
	encoded, err := json.Marshal([]any{campaign, pc, e.intent, e.plan})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("economy-v1:%x", sha256.Sum256(encoded))
	preview.Available = true
	result.Economy = e.plan
	return result, nil
}

// chargePayment pays the actor's one open GM charge. EntryID names it, so a
// replaced or withdrawn charge never matches an open preview.
func (e *economyPreparation) chargePayment(ctx context.Context) error {
	charges, err := openRecords(ctx, e.database, e.campaign.ID, RecordCharge, e.lock)
	if err != nil {
		return err
	}
	for _, record := range forCharacter(charges, e.pc.ID) {
		if record.ID.String() != e.intent.EntryID {
			continue
		}
		var facts ChargeFacts
		if err := json.Unmarshal(record.Facts, &facts); err != nil {
			return err
		}
		if facts.Deckhand != nil {
			agreement, err := preparePaidDeckhand(ctx, e.database, e.campaign, e.pc, record, facts, e.lock)
			if errors.Is(err, ErrDeckhandUnavailable) {
				return e.refuse("Work agreement unavailable.")
			}
			if err != nil {
				return err
			}
			e.plan.Deckhand = agreement
		}
		if offer := facts.Service; offer != nil {
			if e.pc.CurrentLocationID == nil || *e.pc.CurrentLocationID != offer.LocationID {
				return e.refuse(noChargeReason)
			}
			quote, err := QuoteService(ctx, e.database, e.campaign.ID, *offer)
			if err != nil || quote.PriceCP != facts.PriceCP || quote.Label != facts.Label {
				return e.refuse("Service unavailable.")
			}
			e.preview.SourceIDs = append(e.preview.SourceIDs, srd521.ServicesSource)
			// #618 accepts only a player caster with a qualified build and an
			// owned diamond. An offered NPC cannot substitute the payer's build.
			if offer.Kind == "spellcasting" {
				e.say("Revivify quote: %s including the diamond.", srd521.FormatCoinValue(quote.PriceCP))
				return e.refuse("This service cannot cast through a hired caster. No payment is taken.")
			}
		}
		if facts.Story {
			e.say("Pay %s: %s.", srd521.FormatCoinValue(facts.PriceCP), facts.Label)
		} else {
			e.say("GM charge %q: %s.", facts.Label, srd521.FormatCoinValue(facts.PriceCP))
		}
		if ok, err := e.pay(ctx, facts.PriceCP); err != nil || !ok {
			return err
		}
		e.plan.Consume, e.plan.Records = []uuid.UUID{record.ID}, []EconomyRecord{record}
		e.plan.Receipt.Reason = "A GM charge was paid with named coins."
		e.plan.Receipt.SourceIDs = []string{srd521.CoinSourceID}
		e.plan.Narrative = e.pc.Name + " paid a GM charge."
		if facts.Story {
			// The story has told the player and everyone who reads along.
			e.plan.Receipt.Reason = "A price in the story was paid with named coins."
			e.plan.Narrative = fmt.Sprintf("%s paid %s: %s.", e.pc.Name, srd521.FormatCoinValue(facts.PriceCP), facts.Label)
		}
		if facts.Service != nil {
			e.plan.Receipt.SourceIDs = append(e.plan.Receipt.SourceIDs, srd521.ServicesSource)
			e.plan.Receipt.Reason = "A hireling agreement was paid with named coins."
			e.plan.Narrative = e.pc.Name + " paid for a hireling agreement."
		}
		return nil
	}
	return e.refuse(noChargeReason)
}

// lifestyle records the actor's one choice for the open period and charges its
// daily price times the GM's day count. No lifestyle changes any other value.
func (e *economyPreparation) lifestyle(ctx context.Context) error {
	e.preview.SourceIDs = []string{srd521.LifestyleSourceID, srd521.CoinSourceID}
	chosen, ok := srd521.LifestyleNamed(e.intent.EntryID)
	if !ok {
		return e.refuse("Choose Wretched, Squalid, Poor, Modest, Comfortable, Wealthy or Aristocratic.")
	}
	state, err := ReadLifestyle(ctx, e.database, e.campaign.ID, e.pc.ID, e.lock)
	if err != nil {
		return err
	}
	if state == nil {
		return e.refuse(noPeriodReason)
	}
	if err := state.Facts.Validate(); err != nil {
		return e.refuse("The lifestyle period has no valid day count.")
	}
	if state.Choice != nil {
		return e.refuse(paidPeriodReason)
	}
	price := chosen.DailyCP * int64(state.Facts.Days)
	e.say("%s lifestyle for this %s of %d days: %s.", chosen.Name, state.Facts.Unit, state.Facts.Days, priceText(price))
	if price == 0 {
		if !e.free() {
			return e.refuse("A Wretched lifestyle is free; name no coins.")
		}
	} else if ok, err := e.pay(ctx, price); err != nil || !ok {
		return err
	}
	e.plan.Choice = &LifestyleChoiceFacts{PeriodID: state.Period.ID, Lifestyle: chosen.ID}
	e.plan.Records = []EconomyRecord{state.Period}
	e.plan.Receipt.Reason = "A lifestyle was recorded for the current period."
	e.plan.Receipt.PeriodID = state.Period.ID.String()
	e.plan.Receipt.SourceIDs = []string{srd521.LifestyleSourceID}
	e.plan.Narrative = e.pc.Name + " recorded a lifestyle for the current period."
	return nil
}

func priceText(cp int64) string {
	if cp == 0 {
		return "free"
	}
	return srd521.FormatCoinValue(cp)
}

// provision buys one Food, Drink, and Lodging row. Only the GM's mark makes a
// purchase part of the actor's recorded lifestyle.
func (e *economyPreparation) provision(ctx context.Context) error {
	e.preview.SourceIDs = []string{srd521.ProvisionsSourceID, srd521.CoinSourceID}
	row, ok := srd521.ProvisionNamed(e.intent.EntryID)
	if !ok {
		return e.refuse("Choose a row of the Food, Drink, and Lodging table.")
	}
	quantity := e.intent.Quantity
	if quantity < 1 || quantity > srd521.MaxProvisionQuantity {
		return e.refuse(fmt.Sprintf("Choose a whole quantity from 1 to %d.", srd521.MaxProvisionQuantity))
	}
	var mark *EconomyRecord
	var periodID uuid.UUID
	if row.Inclusion {
		state, err := ReadLifestyle(ctx, e.database, e.campaign.ID, e.pc.ID, e.lock)
		if err != nil {
			return err
		}
		if state != nil && state.Choice != nil {
			marks, err := readInclusionMarks(ctx, e.database, e.campaign.ID, e.pc.ID, state.Period.ID, e.lock)
			if err != nil {
				return err
			}
			if found, ok := marks[row.ID]; ok {
				mark, periodID = &found, state.Period.ID
				e.plan.Records = []EconomyRecord{state.Period, *state.ChoiceRecord, found}
			}
		}
	}
	e.plan.Receipt.Item, e.plan.Receipt.Quantity = row.Name, quantity
	e.plan.Receipt.SourceIDs = []string{srd521.ProvisionsSourceID}
	if mark != nil {
		e.say("%s: the GM marked one purchase as included in your lifestyle; it charges nothing.", row.Name)
		if quantity != 1 {
			return e.refuse("The mark covers one purchase: choose quantity 1.")
		}
		if !e.free() {
			return e.refuse("An included purchase charges nothing; name no coins.")
		}
		e.plan.Consume = []uuid.UUID{mark.ID}
		e.plan.Receipt.Included, e.plan.Receipt.PeriodID, e.plan.Receipt.MarkID = true, periodID.String(), mark.ID.String()
		e.plan.Receipt.Reason = "A purchase the GM marked as included in a lifestyle."
		e.plan.Narrative = fmt.Sprintf("%s had %s, recorded as included in a lifestyle.", e.pc.Name, row.Name)
		return nil
	}
	price := row.PriceCP * int64(quantity)
	e.say("%d × %s at %s each: %s.", quantity, row.Name, srd521.FormatCoinValue(row.PriceCP), srd521.FormatCoinValue(price))
	if ok, err := e.pay(ctx, price); err != nil || !ok {
		return err
	}
	e.plan.Receipt.Reason = "Bought at the listed price. It grants no rest, healing or nourishment."
	e.plan.Narrative = fmt.Sprintf("%s bought %d × %s.", e.pc.Name, quantity, row.Name)
	return nil
}

// offer returns the open offer EntryID names, when it is for this direction at
// the actor's current location.
func (e *economyPreparation) offer(ctx context.Context, direction string) (*EconomyRecord, OfferFacts, error) {
	offers, err := openRecords(ctx, e.database, e.campaign.ID, RecordOffer, e.lock)
	if err != nil {
		return nil, OfferFacts{}, err
	}
	for _, record := range offers {
		if record.ID.String() != e.intent.EntryID {
			continue
		}
		var facts OfferFacts
		if err := json.Unmarshal(record.Facts, &facts); err != nil {
			return nil, OfferFacts{}, err
		}
		if facts.Direction != direction || e.pc.CurrentLocationID == nil || facts.LocationID != *e.pc.CurrentLocationID {
			break
		}
		return &record, facts, nil
	}
	return nil, OfferFacts{}, nil
}

// magicTrade is the GM policy and price behind one magic-item offer.
type magicTrade struct {
	listing srd521.MagicListing
	name    string
	policy  EconomyRecord
}

const (
	magicPolicyOffReason = "Buying and selling magic items is off; the GM has not turned it on."
	noMagicPriceReason   = "The GM has set no price for this magic item."
)

// magicOffer reports whether the offer names a magic item. It refuses one
// unless the GM's policy is open and the offer carries the GM's own price: no
// rarity value, listed gear cost or half price ever stands in for it.
func (e *economyPreparation) magicOffer(ctx context.Context, facts OfferFacts) (*magicTrade, bool, error) {
	listing, err := srd521.MagicListingFor(facts.Identity)
	if errors.Is(err, srd521.ErrNoMagicListing) {
		if facts.PriceCP != 0 || facts.Base != "" {
			return nil, false, e.refuse("Only a magic-item offer carries a GM price.")
		}
		return nil, true, nil
	}
	if err != nil {
		return nil, false, err
	}
	policies, err := openRecords(ctx, e.database, e.campaign.ID, RecordMagicPolicy, e.lock)
	if err != nil {
		return nil, false, err
	}
	if len(policies) == 0 {
		return nil, false, e.refuse(magicPolicyOffReason)
	}
	if facts.PriceCP <= 0 || facts.PriceCP > srd521.MaxCoinPriceCP {
		return nil, false, e.refuse(noMagicPriceReason)
	}
	if harm := srd521.HarmsHolder(listing.Slug()); harm != "" {
		return nil, false, e.refuse(harm + ".")
	}
	var base *srd521.EquipmentListing
	if listing.NeedsBase() || facts.Base != "" {
		if base, err = listing.Incorporated(facts.Base); err != nil {
			return nil, false, e.refuse("Cannot trade: " + err.Error() + ".")
		}
	}
	return &magicTrade{listing: listing, name: listing.TradeName(base), policy: policies[0]}, true, nil
}

// purchase buys one item identity: Equipment for exactly its listed cost, or a
// magic item for exactly the GM's price. The offer is for one deal, and the
// bought item is granted once.
func (e *economyPreparation) purchase(ctx context.Context) error {
	e.preview.SourceIDs = []string{srd521.SellingSourceID, srd521.CoinSourceID}
	record, facts, err := e.offer(ctx, srd521.OfferSells)
	if err != nil {
		return err
	}
	if record == nil {
		return e.refuse(noOfferReason)
	}
	magic, ok, err := e.magicOffer(ctx, facts)
	if err != nil || !ok {
		return err
	}
	var grant ItemGrant
	var price int64
	records := []EconomyRecord{*record}
	if magic != nil {
		grant = ItemGrant{Identity: magic.listing.Identity, Base: facts.Base, Name: magic.name, ItemType: magic.listing.ItemType(), Rarity: magic.listing.Rarity}
		price, records = facts.PriceCP, append(records, magic.policy)
		e.preview.SourceIDs = []string{srd521.MagicValueSourceID, srd521.CoinSourceID}
		grant.AmmunitionPieces = magic.listing.Pieces()
		pieces, rolled := "", ""
		if grant.AmmunitionPieces > 0 {
			pieces = fmt.Sprintf("%d pieces of ", grant.AmmunitionPieces)
		}
		if grant.RollsType = magic.listing.RollsType(); grant.RollsType != "" {
			rolled = fmt.Sprintf(" Its %s is rolled when you buy it.", grant.RollsType)
		}
		e.say("Buy %s%s at the GM's price of %s.%s", pieces, grant.Name, srd521.FormatCoinValue(price), rolled)
	} else {
		listing, err := srd521.EquipmentListingFor(facts.Identity)
		if err != nil {
			return e.refuse("Cannot buy: " + err.Error() + ".")
		}
		grant = ItemGrant{Identity: listing.Identity, Name: listing.Name, ItemType: listing.ItemType(), Rarity: "common"}
		price = listing.PriceCP
		_, grant.AmmunitionPieces = srd521.AmmunitionBundle(listing.Identity)
		component, worth, isComponent := listing.Component()
		if isComponent {
			grant.Component, grant.WorthGP = component.ID, worth
			e.say("Buy %s for %s, what it is worth. It is a component for spells.", grant.Name, srd521.FormatCoinValue(price))
		} else if grant.AmmunitionPieces > 0 {
			e.say("Buy one listed bundle of %s (%d pieces) for %s.", grant.Name, grant.AmmunitionPieces, srd521.FormatCoinValue(price))
		} else {
			e.say("Buy %s at its listed price of %s. Buying it enables no property, mastery or effect.", grant.Name, srd521.FormatCoinValue(price))
		}
	}
	if ok, err := e.pay(ctx, price); err != nil || !ok {
		return err
	}
	if grant.Component == "" {
		e.preview.SourceIDs = append(e.preview.SourceIDs, grant.Identity)
	}
	e.plan.Grant = &grant
	e.plan.Records = records
	if !facts.Story {
		e.plan.Consume = []uuid.UUID{record.ID}
	}
	e.plan.Receipt.Item, e.plan.Receipt.Quantity = grant.Name, max(1, grant.AmmunitionPieces)
	e.plan.Receipt.SourceIDs = []string{srd521.CoinSourceID, grant.Identity}
	if grant.Component != "" {
		e.plan.Receipt.SourceIDs = []string{srd521.CoinSourceID}
		e.plan.Receipt.Reason = "Bought for what it is worth."
		e.plan.Narrative = fmt.Sprintf("%s bought %s.", e.pc.Name, grant.Name)
		return nil
	}
	if magic != nil {
		// The public history never states a GM-set price.
		e.plan.Receipt.Reason = "Bought at a price the GM set."
		e.plan.Narrative = fmt.Sprintf("%s bought %s at a price the GM set.", e.pc.Name, grant.Name)
		return nil
	}
	e.plan.Receipt.Reason = "Bought at the listed price."
	e.plan.Narrative = fmt.Sprintf("%s bought %s at its listed price of %s.", e.pc.Name, grant.Name, srd521.FormatCoinValue(price))
	if grant.AmmunitionPieces > 0 {
		e.plan.Narrative = fmt.Sprintf("%s bought one %s bundle (%d pieces) for %s.", e.pc.Name, grant.Name, grant.AmmunitionPieces, srd521.FormatCoinValue(price))
	}
	return nil
}

// sale sells one owned item: Equipment for half its listed cost, a gem, an art
// object or a GM-recorded valuable for its full value, or a magic item for
// exactly the GM's price.
func (e *economyPreparation) sale(ctx context.Context) error {
	e.preview.SourceIDs = []string{srd521.SellingSourceID, srd521.CoinSourceID}
	record, facts, err := e.offer(ctx, srd521.OfferBuys)
	if err != nil {
		return err
	}
	if record == nil {
		return e.refuse(noOfferReason)
	}
	magic, ok, err := e.magicOffer(ctx, facts)
	if err != nil || !ok {
		return err
	}
	consume, used := []uuid.UUID{}, []EconomyRecord{*record}
	if !facts.Story {
		consume = append(consume, record.ID)
	}
	var price int64
	var valuable *ValuableFacts
	var identityID, name string
	share := "half its listed price"
	if id, ok := ValuableRecordID(facts.Identity); ok {
		valuables, err := openRecords(ctx, e.database, e.campaign.ID, RecordValuable, e.lock)
		if err != nil {
			return err
		}
		for _, r := range forCharacter(valuables, e.pc.ID) {
			if r.ID != id {
				continue
			}
			var f ValuableFacts
			if err := json.Unmarshal(r.Facts, &f); err != nil {
				return err
			}
			valuable, price = &f, f.ValueCP
			consume, used = append(consume, r.ID), append(used, r)
		}
		if valuable == nil {
			return e.refuse("No GM-recorded valuable of yours matches this offer.")
		}
	} else if magic != nil {
		identityID, name, price = magic.listing.Identity, magic.name, facts.PriceCP
		used = append(used, magic.policy)
		e.preview.SourceIDs = []string{srd521.MagicValueSourceID, srd521.CoinSourceID}
	} else {
		listing, err := srd521.EquipmentListingFor(facts.Identity)
		if err != nil {
			return e.refuse("Cannot sell: " + err.Error() + ".")
		}
		if price, err = listing.SalePriceCP(); err != nil {
			return e.refuse("Cannot sell: " + err.Error() + ".")
		}
		identityID, name = listing.Identity, listing.Name
		if listing.KeepsValue() {
			share = "its full value"
		}
	}
	items, err := e.ownedItems(ctx)
	if err != nil {
		return err
	}
	transports, err := ReadTransports(ctx, e.database, e.campaign.ID, e.lock)
	if err != nil {
		return err
	}
	gear, err := readGear(ctx, e.database, e.campaign.ID, e.pc.ID, e.lock)
	if err != nil {
		return err
	}
	holdings, err := readAmmoHoldings(ctx, e.database, e.campaign.ID, e.pc.ID)
	if err != nil {
		return err
	}
	sales := []EconomySale{}
	for _, item := range items {
		identity := readItemIdentity(item.Properties)
		if valuable != nil && item.ItemID != valuable.ItemID || valuable == nil && (identity.Identity != identityID || identity.Base != facts.Base) {
			continue
		}
		equipped := item.Reason != ""
		packed, err := BackpackItemReason(gear, item.ItemID)
		if err != nil {
			return err
		}
		item.Reason = ""
		switch carrier := carrierOf(transports, item.ItemID); {
		case AmmoHoldingReason(item.Properties, item.ItemID, holdings) != "":
			item.Reason = AmmoHoldingReason(item.Properties, item.ItemID, holdings)
		case identity.Unreadable:
			item.Reason = "Its acquisition record cannot be read."
		case identity.Crafted:
			item.Reason = "Its acquisition record names a crafting receipt; the sale of a crafted item is unavailable."
		case identity.Lent != "":
			item.Reason = identity.Lent
		case identity.AmmunitionPieces:
			item.Reason = "These are individual ammunition pieces, not a listed bundle for sale."
		case identity.CoinRecord:
			item.Reason = "The coin record cannot be sold."
		case equipped:
			item.Reason = "Unequip it before selling it."
		case carrier != nil:
			item.Reason = "Unload it from " + carrier.Title() + " before selling it."
		case packed != "":
			item.Reason = packed
		case valuable != nil && (item.Quantity != 1 || identity.Equipment):
			item.Reason = "The recorded object changed; the GM must record it again."
		}
		sales = append(sales, item)
	}
	sellable := 0
	for _, item := range sales {
		e.preview.Targets = append(e.preview.Targets, ActionTarget{ID: item.ItemID, Label: item.Name, UnavailableReason: item.Reason})
		if item.Reason == "" {
			sellable++
		}
	}
	switch {
	case valuable != nil:
		e.say("Sell the recorded valuable for its full value of %s.", srd521.FormatCoinValue(price))
	case magic != nil:
		e.say("Sell one %s at the GM's price of %s.", name, srd521.FormatCoinValue(price))
	default:
		e.say("Sell one %s for %s: %s.", name, share, srd521.FormatCoinValue(price))
	}
	if sellable == 0 {
		reason := "You own nothing this offer buys."
		if len(sales) > 0 {
			reason = sales[0].Reason
		}
		return e.refuse(reason)
	}
	if ok, err := e.credit(ctx, price); err != nil || !ok {
		return err
	}
	e.plan.Sales, e.plan.Consume, e.plan.Records = sales, consume, used
	e.plan.Receipt.Quantity = 1
	if valuable != nil {
		e.plan.Receipt.Reason = "A recorded valuable was sold at its full value."
		e.plan.Receipt.SourceIDs = []string{srd521.SellingSourceID}
		e.plan.Narrative = e.pc.Name + " sold a valuable at its full recorded value."
		return nil
	}
	e.plan.Receipt.Item = name
	if magic != nil {
		e.plan.Receipt.Reason = "Sold at a price the GM set."
		e.plan.Receipt.SourceIDs = []string{srd521.CoinSourceID, identityID}
		e.plan.Narrative = fmt.Sprintf("%s sold %s at a price the GM set.", e.pc.Name, name)
		return nil
	}
	e.plan.Receipt.Reason = "Sold for half the listed price."
	e.plan.Receipt.SourceIDs = []string{srd521.SellingSourceID, identityID}
	if listing, err := srd521.EquipmentListingFor(identityID); err == nil && listing.Category == srd521.ComponentCategory {
		e.plan.Receipt.Reason, e.plan.Receipt.SourceIDs = "Sold for "+share+".", []string{srd521.SellingSourceID}
	}
	e.plan.Narrative = fmt.Sprintf("%s sold %s for %s.", e.pc.Name, name, share)
	return nil
}

// ownedItems reads the actor's items. Reason is set here only to mark an
// equipped item.
func (e *economyPreparation) ownedItems(ctx context.Context) ([]EconomySale, error) {
	locking := ""
	if e.lock {
		locking = " FOR UPDATE"
	}
	rows, err := e.database.Query(ctx, `SELECT id,name,quantity,properties,CASE WHEN equipped THEN 'equipped' ELSE '' END FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 ORDER BY id`+locking, e.campaign.ID, e.pc.ID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (EconomySale, error) {
		var s EconomySale
		err := row.Scan(&s.ItemID, &s.Name, &s.Quantity, &s.Properties, &s.Reason)
		return s, err
	})
}

// ItemIdentity is what an item record says about trading it.
type ItemIdentity struct {
	// AmmunitionPieces marks a purchased bundle converted into individual pieces.
	AmmunitionPieces bool
	// Identity is the catalogue variant ID of a bought item, or of an item a
	// creation build saved under its SRD slug. A spell component with a recorded
	// worth has the identity of its own listing.
	Identity string
	// Equipment reports that the record names any SRD item identity.
	Equipment bool
	// Base is the Equipment a magic item incorporates, and Barding the armor a
	// barding record is derived from. Bought marks one unit of a listed row.
	Base    string
	Barding string
	Bought  bool
	Crafted bool
	// Lent says why an item that magic is at work on isn't the character's to sell, or "".
	Lent       string
	CoinRecord bool
	Unreadable bool
}

func readItemIdentity(properties []byte) ItemIdentity {
	var members map[string]json.RawMessage
	if json.Unmarshal(properties, &members) != nil {
		return ItemIdentity{Unreadable: true}
	}
	var out ItemIdentity
	_, out.CoinRecord = members["srd521_gold"]
	var identity, slug string
	_ = json.Unmarshal(members["srd521_item"], &identity)
	_ = json.Unmarshal(members["srd521_id"], &slug)
	_ = json.Unmarshal(members["srd521_base"], &out.Base)
	_ = json.Unmarshal(members["srd521_barding"], &out.Barding)
	_, bought := members["srd521_item"]
	_, built := members["srd521_id"]
	_, barding := members["srd521_barding"]
	out.Equipment = bought || built || barding
	out.AmmunitionPieces = bought && string(members[AmmunitionUnitKey]) == `"piece"`
	out.Bought = bought && !out.AmmunitionPieces
	switch {
	case bought:
		out.Identity = identity
	case built:
		var worth int
		_ = json.Unmarshal(members["value_gp"], &worth)
		out.Identity = cmp.Or(srd521.ComponentIdentity(slug, worth), srd521.EquipmentIdentityForSlug(slug))
	}
	for key, reason := range map[string]string{
		srd521.ItemFadesKey:   "It came out of the Hat of Many Spells and disappears within the hour.",
		srd521.ItemPendingKey: "Magic is still coming out of it.",
		srd521.ItemOpenKey:    "It lies open somewhere. Fold it up first.",
		srd521.ItemWorksKey:   "Its magic is still at work.",
	} {
		if raw, ok := members[key]; ok && string(raw) != "null" {
			out.Lent = reason
		}
	}
	if raw, ok := members["srd521_acquisition"]; ok {
		var acquisition map[string]json.RawMessage
		if json.Unmarshal(raw, &acquisition) != nil || acquisition == nil {
			out.Unreadable = true
		} else if crafting, ok := acquisition["crafting_receipt"]; ok && !slices.Contains([]string{"null", `""`}, string(crafting)) {
			out.Crafted = true
		}
	}
	return out
}

// ReadItemIdentity reports what an item's properties say about trading it.
func ReadItemIdentity(properties []byte) ItemIdentity { return readItemIdentity(properties) }

// ReadSheetEconomy is the owner-only coin state of one character: the holding,
// its open GM charge, the offers where it stands and the lifestyle period.
func ReadSheetEconomy(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter) (*srd521.SheetEconomy, error) {
	out := &srd521.SheetEconomy{}
	holding, reason, err := ReadCoinHolding(ctx, database, campaignID, pc.ID, false)
	if err != nil {
		return nil, err
	}
	if holding == nil {
		out.PurseUnavailable = reason
	} else if out.Purse, err = srd521.NewCoinPurse(holding.Coins); err != nil {
		return nil, err
	} else {
		out.Provisions = srd521.Provisions()
	}
	charges, err := openRecords(ctx, database, campaignID, RecordCharge, false)
	if err != nil {
		return nil, err
	}
	for _, record := range forCharacter(charges, pc.ID) {
		var facts ChargeFacts
		if err := json.Unmarshal(record.Facts, &facts); err != nil {
			return nil, err
		}
		if offer := facts.Service; offer != nil {
			if pc.CurrentLocationID == nil || *pc.CurrentLocationID != offer.LocationID {
				continue
			}
			quote, err := QuoteService(ctx, database, campaignID, *offer)
			if err != nil || quote.PriceCP != facts.PriceCP || quote.Label != facts.Label {
				continue
			}
		}
		out.Charge = &srd521.PendingCharge{ID: record.ID.String(), Label: facts.Label, PriceCP: facts.PriceCP, Story: facts.Story}
	}
	if out.Offers, err = sheetOffers(ctx, database, campaignID, pc); err != nil {
		return nil, err
	}
	state, err := ReadLifestyle(ctx, database, campaignID, pc.ID, false)
	if err != nil || state == nil {
		return out, err
	}
	lifestyle := &srd521.SheetLifestyle{PeriodID: state.Period.ID.String(), Unit: state.Facts.Unit, Days: state.Facts.Days, Options: srd521.Lifestyles()}
	for i := range lifestyle.Options {
		lifestyle.Options[i].PeriodCP = lifestyle.Options[i].DailyCP * int64(state.Facts.Days)
	}
	if state.Choice != nil {
		lifestyle.Choice = state.Choice.Lifestyle
		marks, err := readInclusionMarks(ctx, database, campaignID, pc.ID, state.Period.ID, false)
		if err != nil {
			return nil, err
		}
		for _, row := range srd521.Provisions() {
			if _, ok := marks[row.ID]; ok {
				lifestyle.IncludedRows = append(lifestyle.IncludedRows, row.ID)
			}
		}
	}
	out.Lifestyle = lifestyle
	return out, nil
}

// sheetOffers lists the offers at the character's location. A valuable's offer
// is shown only to its owner.
func sheetOffers(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter) ([]srd521.SheetOffer, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	offers, err := openRecords(ctx, database, campaignID, RecordOffer, false)
	if err != nil {
		return nil, err
	}
	var valuables []EconomyRecord
	out := []srd521.SheetOffer{}
	for _, record := range offers {
		var facts OfferFacts
		if err := json.Unmarshal(record.Facts, &facts); err != nil {
			return nil, err
		}
		if facts.LocationID != *pc.CurrentLocationID {
			continue
		}
		offer := srd521.SheetOffer{ID: record.ID.String(), Direction: facts.Direction, Story: facts.Story}
		if id, ok := ValuableRecordID(facts.Identity); ok {
			if valuables == nil {
				if valuables, err = openRecords(ctx, database, campaignID, RecordValuable, false); err != nil {
					return nil, err
				}
			}
			owned := forCharacter(valuables, pc.ID)
			index := slices.IndexFunc(owned, func(r EconomyRecord) bool { return r.ID == id })
			if index < 0 {
				continue
			}
			var value ValuableFacts
			if err := json.Unmarshal(owned[index].Facts, &value); err != nil {
				return nil, err
			}
			if err := database.QueryRow(ctx, `SELECT COALESCE((SELECT name FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3),'')`, value.ItemID, campaignID, pc.ID).Scan(&offer.Name); err != nil {
				return nil, err
			}
			offer.PriceCP = value.ValueCP
		} else if magic, err := srd521.MagicListingFor(facts.Identity); err == nil {
			var base *srd521.EquipmentListing
			if facts.Base != "" {
				if base, err = magic.Incorporated(facts.Base); err != nil {
					offer.Unavailable = err.Error()
				}
			}
			offer.Name = magic.TradeName(base)
			policies, err := openRecords(ctx, database, campaignID, RecordMagicPolicy, false)
			if err != nil {
				return nil, err
			}
			switch {
			case len(policies) == 0:
				offer.Unavailable = magicPolicyOffReason
			case facts.PriceCP <= 0:
				offer.Unavailable = noMagicPriceReason
			case srd521.HarmsHolder(magic.Slug()) != "":
				offer.Unavailable = srd521.HarmsHolder(magic.Slug()) + "."
			case offer.Unavailable == "":
				offer.PriceCP = facts.PriceCP
			}
		} else if !errors.Is(err, srd521.ErrNoMagicListing) {
			return nil, err
		} else if listing, err := srd521.EquipmentListingFor(facts.Identity); err != nil {
			offer.Name, offer.Unavailable = facts.Identity, err.Error()
		} else {
			offer.Name, offer.PriceCP = listing.Name, listing.PriceCP
			if facts.Direction == srd521.OfferBuys {
				if offer.PriceCP, err = listing.SalePriceCP(); err != nil {
					offer.Unavailable = err.Error()
				}
			}
		}
		out = append(out, offer)
	}
	return out, nil
}
