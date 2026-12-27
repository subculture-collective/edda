package game

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	// StoryItemReceipt is the kind of the private receipt of an item the
	// storyteller gave, and StoryItemLossReceipt of one it took away.
	StoryItemReceipt     = "story-item"
	StoryItemLossReceipt = "story-item-loss"

	// StoryItemKey marks an object that matters only to the story. It has no
	// weight and no effect.
	StoryItemKey = "srd521_story_item"
)

// AskedPayment is a price the storyteller named and the player hasn't paid.
type AskedPayment struct {
	Label   string
	PriceCP int64
}

// PricedGoods is one thing that a place sells or buys, with its price for the
// character.
type PricedGoods struct {
	Name    string
	PriceCP int64
}

// GoodsOnOffer is what the storyteller put on offer where the character is.
type GoodsOnOffer struct{ Sells, Buys []PricedGoods }

// storyCharacter reads and locks the character that a storyteller's tool acts
// on.
func (s *StoryService) storyCharacter(ctx context.Context, campaign, actor uuid.UUID) (domain.PlayerCharacter, error) {
	c, pc, err := ReadActionSnapshot(ctx, s.db, campaign, actor, uuid.Nil, true)
	switch {
	case err != nil:
		return pc, fmt.Errorf("read the character: %w", err)
	case c.RulesVersion != domain.RulesVersionSRD521:
		return pc, errors.New("goods change hands this way only in an SRD 5.2.1 campaign")
	case pc.Status != "active":
		return pc, errors.New("the character isn't active")
	}
	return pc, nil
}

// storyLimit is the most, in Copper Pieces, that one gift to a character of
// this level can be worth.
func storyLimit(level int) int64 {
	for _, limit := range storyCoinCaps {
		if level >= limit.level {
			return int64(limit.gp) * 100
		}
	}
	return 0
}

// AskPayment opens one exact price the player can pay on the sheet, in place of
// the storyteller's last one.
func (s *StoryService) AskPayment(ctx context.Context, campaign, actor uuid.UUID, coins srd521.Coins, label string) (map[string]any, error) {
	if _, err := s.storyCharacter(ctx, campaign, actor); err != nil {
		return nil, err
	}
	price, err := coins.ValueCP()
	if err != nil {
		return nil, err
	}
	facts := ChargeFacts{Story: true, PriceCP: price, Label: label}
	if err := facts.Validate(); err != nil {
		return nil, err
	}
	holding, unavailable, err := ReadCoinHolding(ctx, s.db, campaign, actor, true)
	if err != nil {
		return nil, fmt.Errorf("read the purse: %w", err)
	}
	if holding == nil {
		return nil, errors.New(unavailable)
	}
	held, err := holding.Coins.ValueCP()
	if err != nil {
		return nil, err
	}
	if held < price {
		return nil, fmt.Errorf("the character's coins are worth only %s, so they can't pay %s; let the story deal with that", srd521.FormatCoinValue(held), srd521.FormatCoinValue(price))
	}
	charges, err := openRecords(ctx, s.db, campaign, RecordCharge, true)
	if err != nil {
		return nil, fmt.Errorf("read open payments: %w", err)
	}
	for _, record := range forCharacter(charges, actor) {
		var open ChargeFacts
		if err := json.Unmarshal(record.Facts, &open); err != nil {
			return nil, err
		}
		if !open.Story {
			return nil, fmt.Errorf("the character still has another payment open on the sheet (%s); it has to be settled first", open.Label)
		}
		if err := s.withdrawRecord(ctx, record.ID); err != nil {
			return nil, err
		}
	}
	record, err := OpenEconomyRecord(ctx, s.db, campaign, &actor, RecordCharge, "", facts)
	if err != nil {
		return nil, fmt.Errorf("ask for the payment: %w", err)
	}
	return map[string]any{"payment_id": record.ID.String(), "label": facts.Label, "price": srd521.FormatCoinValue(price), "price_cp": price}, nil
}

func (s *StoryService) withdrawRecord(ctx context.Context, id uuid.UUID) error {
	if _, err := s.db.Exec(ctx, `UPDATE srd521_economy_records SET status='withdrawn',updated_at=clock_timestamp() WHERE id=$1 AND status='open'`, id); err != nil {
		return fmt.Errorf("withdraw an earlier offer: %w", err)
	}
	return nil
}

// ReadAskedPayment returns the price the storyteller named for actor, or nil
// when nothing waits to be paid.
func ReadAskedPayment(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID) (*AskedPayment, error) {
	charges, err := openRecords(ctx, database, campaign, RecordCharge, false)
	if err != nil {
		return nil, fmt.Errorf("read the asked payment: %w", err)
	}
	for _, record := range forCharacter(charges, actor) {
		var facts ChargeFacts
		if err := json.Unmarshal(record.Facts, &facts); err != nil {
			return nil, err
		}
		if facts.Story {
			return &AskedPayment{Label: facts.Label, PriceCP: facts.PriceCP}, nil
		}
	}
	return nil, nil
}

// ClearAskedPayment withdraws the payments the storyteller asked for, when the
// story has moved on without them. It leaves the owner's own charges alone.
func ClearAskedPayment(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) error {
	if _, err := database.Exec(ctx, `UPDATE srd521_economy_records SET status='withdrawn',updated_at=clock_timestamp() WHERE campaign_id=$1 AND kind=$2 AND status='open' AND facts->>'story'='true'`,
		dbutil.ToPgtype(campaign), RecordCharge); err != nil {
		return fmt.Errorf("withdraw the asked payment: %w", err)
	}
	return nil
}

// OfferGoods replaces what the storyteller had on offer where the character is.
// The owner's own offers there stay.
func (s *StoryService) OfferGoods(ctx context.Context, campaign, actor uuid.UUID, offer tools.GoodsOffer) (map[string]any, error) {
	pc, err := s.storyCharacter(ctx, campaign, actor)
	if err != nil {
		return nil, err
	}
	if pc.CurrentLocationID == nil {
		return nil, errors.New("the character isn't at a location, so nobody can trade with them")
	}
	carried, err := s.carriedItems(ctx, campaign, actor)
	if err != nil {
		return nil, err
	}
	leftOut := []string{}
	wanted := map[string]OfferFacts{}
	priced := map[string][]map[string]any{srd521.OfferSells: {}, srd521.OfferBuys: {}}
	for _, list := range []struct {
		direction string
		names     []string
	}{{srd521.OfferSells, offer.Sells}, {srd521.OfferBuys, offer.Buys}} {
		for _, name := range list.names {
			listing, err := goodsNamed(name, list.direction, carried)
			price := listing.PriceCP
			if err == nil && list.direction == srd521.OfferBuys {
				price, err = listing.SalePriceCP()
			}
			if err != nil {
				leftOut = append(leftOut, name+": "+err.Error())
				continue
			}
			facts := OfferFacts{Story: true, LocationID: *pc.CurrentLocationID, Direction: list.direction, Identity: listing.Identity}
			if _, twice := wanted[facts.subject()]; twice {
				continue
			}
			wanted[facts.subject()] = facts
			priced[list.direction] = append(priced[list.direction], map[string]any{"name": listing.Name, "price": srd521.FormatCoinValue(price)})
		}
	}
	if len(wanted) == 0 && len(leftOut) > 0 {
		return nil, errors.New("nothing was offered: " + strings.Join(leftOut, "; "))
	}
	open, err := openRecords(ctx, s.db, campaign, RecordOffer, true)
	if err != nil {
		return nil, fmt.Errorf("read open offers: %w", err)
	}
	for _, record := range open {
		var facts OfferFacts
		if err := json.Unmarshal(record.Facts, &facts); err != nil {
			return nil, err
		}
		_, keep := wanted[record.Subject]
		if keep {
			delete(wanted, record.Subject)
		} else if facts.Story && facts.LocationID == *pc.CurrentLocationID {
			if err := s.withdrawRecord(ctx, record.ID); err != nil {
				return nil, err
			}
		}
	}
	for subject, facts := range wanted {
		if _, err := OpenEconomyRecord(ctx, s.db, campaign, nil, RecordOffer, subject, facts); err != nil {
			return nil, fmt.Errorf("offer %s: %w", facts.Identity, err)
		}
	}
	result := map[string]any{"location_id": pc.CurrentLocationID.String(), "sells": priced[srd521.OfferSells], "buys": priced[srd521.OfferBuys]}
	if len(leftOut) > 0 {
		result["left_out"] = leftOut
	}
	return result, nil
}

// goodsNamed finds the listed Equipment a name on offer means. What someone
// would buy can be named as the character's own item is.
func goodsNamed(name, direction string, carried []carriedItem) (srd521.EquipmentListing, error) {
	if direction == srd521.OfferBuys {
		for _, item := range carried {
			if srd521.EquipmentNameKey(item.name) != srd521.EquipmentNameKey(name) {
				continue
			}
			if listing, err := srd521.EquipmentListingFor(item.identity.Identity); err == nil {
				return listing, nil
			}
		}
	}
	return srd521.EquipmentNamed(name)
}

// ReadGoodsOnOffer returns what the storyteller put on offer where the
// character is, or nil when that is nothing.
func ReadGoodsOnOffer(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter) (*GoodsOnOffer, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil
	}
	records, err := openRecords(ctx, database, campaign, RecordOffer, false)
	if err != nil {
		return nil, fmt.Errorf("read the goods on offer: %w", err)
	}
	goods := &GoodsOnOffer{}
	for _, record := range records {
		var facts OfferFacts
		if err := json.Unmarshal(record.Facts, &facts); err != nil {
			return nil, err
		}
		if !facts.Story || facts.LocationID != *pc.CurrentLocationID {
			continue
		}
		listing, err := srd521.EquipmentListingFor(facts.Identity)
		if err != nil {
			continue
		}
		if facts.Direction == srd521.OfferSells {
			goods.Sells = append(goods.Sells, PricedGoods{listing.Name, listing.PriceCP})
		} else if price, err := listing.SalePriceCP(); err == nil {
			goods.Buys = append(goods.Buys, PricedGoods{listing.Name, price})
		}
	}
	if len(goods.Sells)+len(goods.Buys) == 0 {
		return nil, nil
	}
	byName := func(a, b PricedGoods) int { return strings.Compare(a.Name, b.Name) }
	slices.SortFunc(goods.Sells, byName)
	slices.SortFunc(goods.Buys, byName)
	return goods, nil
}

// GiveItem puts an item in the character's inventory. Listed equipment is saved
// as the character's starting equipment is, so everything the sheet does with
// that works with this.
func (s *StoryService) GiveItem(ctx context.Context, campaign, actor uuid.UUID, gift tools.ItemGift) (map[string]any, error) {
	pc, err := s.storyCharacter(ctx, campaign, actor)
	if err != nil {
		return nil, err
	}
	receipt := uuid.New()
	name, itemType, rarity, description := gift.Name, string(domain.ItemTypeQuest), "common", &gift.Description
	properties := map[string]any{StoryItemKey: true}
	magic, isMagic, err := srd521.MagicGiftNamed(cmp.Or(gift.Equipment, gift.Name))
	if err != nil {
		return nil, err
	}
	written, err := bookGift(gift)
	if err != nil {
		return nil, err
	}
	if gift.Equipment != "" && isSpellbook(gift.Equipment) {
		if written == nil {
			return s.returnSpellbook(ctx, campaign, pc, gift)
		}
		name, itemType, description = "Another Wizard's Spellbook", string(domain.ItemTypeMisc), nil
		properties = map[string]any{"srd521_id": srd521.SpellbookID, srd521.BookSpellsKey: written}
	} else if isMagic && gift.Equipment != "" {
		if err := s.magicGiftAllowed(ctx, campaign, pc, magic, gift.Quantity); err != nil {
			return nil, err
		}
		name, itemType, rarity, description = magic.Item.Name, magic.Item.Listing.ItemType(), magic.Item.Listing.Rarity, nil
		properties = magic.Properties
		properties["srd521_acquisition"] = map[string]any{"kind": givenItemKind, "receipt": receipt}
	} else if isMagic {
		return nil, fmt.Errorf("%s is a magic item; give it as equipment, or give this object a name of its own", magic.Item.Name)
	} else if gift.Equipment != "" {
		listed, err := srd521.StoryGiftNamed(gift.Equipment)
		if err != nil {
			return nil, fmt.Errorf("%w. Give an object that matters only to the story with a name and a description", err)
		}
		most := tools.MaxGivenItems
		if listed.Pieces > 1 {
			most = tools.MaxGivenPieces
		} else if listed.Single {
			most = 1
		}
		if gift.Quantity > most {
			return nil, fmt.Errorf("give at most %d of %s at once", most, listed.Name)
		}
		if worth, limit := listed.PriceCP*int64(gift.Quantity)/int64(listed.Pieces), storyLimit(pc.Level); worth > limit {
			return nil, fmt.Errorf("that is worth %s, more than the %s a level %d character can be given at once", srd521.FormatCoinValue(worth), srd521.FormatCoinValue(limit), pc.Level)
		}
		name, itemType, description = listed.Name, listed.ItemType, nil
		properties = map[string]any{"srd521_id": listed.ID}
		if listed.ComponentGP > 0 {
			properties["value_gp"] = listed.ComponentGP
		}
		// The day's food and water ask where they came from.
		if listed.ID == "rations" || listed.ID == "waterskin" {
			properties["srd521_acquisition"] = map[string]any{"kind": givenItemKind, "receipt": receipt}
		}
	} else if listed, err := srd521.StoryGiftNamed(name); err == nil {
		return nil, fmt.Errorf("%s is on the equipment list; give it as equipment, or give this object a name of its own", listed.Name)
	} else if written != nil {
		properties["srd521_id"], properties[srd521.BookSpellsKey] = srd521.SpellNotesID, written
	}
	encoded, err := json.Marshal(properties)
	if err != nil {
		return nil, err
	}
	var item uuid.UUID
	if err := s.db.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,description,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,$4,$5,$6,false,$7,$8) RETURNING id`,
		dbutil.ToPgtype(campaign), actor, name, description, itemType, rarity, gift.Quantity, encoded).Scan(&item); err != nil {
		return nil, fmt.Errorf("give %s: %w", name, err)
	}
	operands := map[string]any{"item_id": item, "name": name, "quantity": gift.Quantity, "properties": json.RawMessage(encoded), "reason": gift.Reason}
	result := map[string]any{"item_id": item.String(), "name": name, "quantity": gift.Quantity, "reason": gift.Reason}
	if written != nil {
		if note := textNote(pc, properties["srd521_id"] == srd521.SpellbookID); note != "" {
			result["note"] = note
		}
	}
	if isMagic {
		result["gives"] = magic.Item.Gives()
		if note := giftNote(pc, item, magic.Item, encoded); note != "" {
			result["note"] = note
		}
		if magic.Permanent() {
			operands[permanentGiftKey] = true
		}
	}
	if err := s.itemReceipt(ctx, campaign, actor, receipt, StoryItemReceipt, operands); err != nil {
		return nil, err
	}
	return result, nil
}

func isSpellbook(name string) bool {
	return srd521.EquipmentNameKey(name) == srd521.EquipmentNameKey("Spellbook")
}

// bookGift reads the spells written in a given text, or nil without any.
func bookGift(gift tools.ItemGift) ([]string, error) {
	switch {
	case len(gift.Spells) == 0:
		return nil, nil
	case gift.Equipment != "" && !isSpellbook(gift.Equipment):
		return nil, errors.New("only a Spellbook, or a story object with a name and a description, holds spells")
	}
	return srd521.WizardBookSpells(gift.Spells)
}

// textNote says what the character needs to use a text with Wizard spells.
func textNote(pc domain.PlayerCharacter, sealed bool) string {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	switch {
	case json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build.Class != "wizard":
		return "only a Wizard can copy the spells, and this character isn't one"
	case sealed:
		return "the character can read it only after casting Identify on it"
	}
	return ""
}

// returnSpellbook gives the character back a spellbook of its own that it lost
// or gave away, the one its sheet names first.
func (s *StoryService) returnSpellbook(ctx context.Context, campaign uuid.UUID, pc domain.PlayerCharacter, gift tools.ItemGift) (map[string]any, error) {
	var item uuid.UUID
	var name string
	err := s.db.QueryRow(ctx, `UPDATE items SET player_character_id=$1,updated_at=clock_timestamp() WHERE id=(
 SELECT i.id FROM items i WHERE i.campaign_id=$2 AND i.player_character_id IS NULL AND i.quantity>0 AND i.properties->>'srd521_id'=$3 AND i.properties->>$4=$5
 ORDER BY (i.id::text=(SELECT p.stats#>>'{srd521,features,spellbook,item}' FROM player_characters p WHERE p.id=$1)) DESC NULLS LAST,i.updated_at DESC,i.id LIMIT 1)
 RETURNING id,name`, pc.ID, campaign, srd521.SpellbookID, srd521.WizardOwnerKey, pc.ID.String()).Scan(&item, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errors.New("this character has lost no spellbook of its own. Name the spells of another Wizard's spellbook, or give a Book, in which a Wizard can write a new one")
	}
	if err != nil {
		return nil, fmt.Errorf("give the spellbook back: %w", err)
	}
	if err := s.itemReceipt(ctx, campaign, pc.ID, uuid.New(), StoryItemReceipt, map[string]any{"item_id": item, "name": name, "quantity": 1, "returned": true, "reason": gift.Reason}); err != nil {
		return nil, err
	}
	return map[string]any{"item_id": item.String(), "name": name, "quantity": 1, "reason": gift.Reason, "note": "the character's own spellbook is back"}, nil
}

// giftNote says why the character can't use the magic item it was given, or "".
func giftNote(pc domain.PlayerCharacter, id uuid.UUID, item srd521.MagicItem, properties []byte) string {
	switch {
	case item.Scroll != nil && len(itemSpells(pc, id, properties, false)) == 0:
		return "this character can't cast it: the spell isn't on the character's class list"
	case !srd521.IsSpellItem(item.Family):
		return ""
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || srd521.CanAttuneTo(sheet, item.Family) != "" {
		return "this character can't attune to it: only a spellcaster can"
	}
	return ""
}

const (
	// permanentGiftKey marks the receipt of a given magic item that isn't used
	// up.
	permanentGiftKey = "permanent_magic_item"
	// maxGivenPotions is how many magic potions or copies of a scroll one gift
	// can hold.
	maxGivenPotions = 2
)

// magicGiftAllowed says why the storyteller can't give a magic item now. The
// source leaves treasure to the GM: these limits are Edda's own. A rarity
// starts at a character level, and the story gives at most as many permanent
// magic items as the character has levels.
func (s *StoryService) magicGiftAllowed(ctx context.Context, campaign uuid.UUID, pc domain.PlayerCharacter, gift srd521.MagicGift, quantity int) error {
	if from := gift.FromLevel(); pc.Level < from {
		return fmt.Errorf("%s is %s: it is for characters of level %d or higher, and this one is level %d", gift.Item.Name, gift.Rarity(), from, pc.Level)
	}
	if !gift.Permanent() {
		if quantity > maxGivenPotions {
			return fmt.Errorf("give at most %d of %s at once", maxGivenPotions, gift.Item.Name)
		}
		return nil
	}
	if quantity > 1 {
		return fmt.Errorf("give one %s at a time", gift.Item.Name)
	}
	var given int
	if err := s.db.QueryRow(ctx, `SELECT count(*) FROM srd521_coin_receipts WHERE campaign_id=$1 AND character_id=$2 AND kind=$3 AND operands->$4='true'::jsonb`, dbutil.ToPgtype(campaign), pc.ID, StoryItemReceipt, permanentGiftKey).Scan(&given); err != nil {
		return fmt.Errorf("count the magic items given: %w", err)
	}
	if given >= pc.Level {
		return fmt.Errorf("the story has already given this level %d character %d lasting magic items, one for each level; give the next one after a level, or give a potion", pc.Level, given)
	}
	return nil
}

func (s *StoryService) itemReceipt(ctx context.Context, campaign, actor, id uuid.UUID, kind string, operands map[string]any) error {
	encoded, err := json.Marshal(operands)
	if err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `INSERT INTO srd521_coin_receipts(action_id,campaign_id,character_id,kind,operands) VALUES($1,$2,$3,$4,$5)`, id, dbutil.ToPgtype(campaign), actor, kind, encoded); err != nil {
		return fmt.Errorf("record the item: %w", err)
	}
	return nil
}

// carriedItem is one item record of a character.
type carriedItem struct {
	id         uuid.UUID
	name       string
	quantity   int
	equipped   bool
	rarity     string
	properties []byte
	identity   ItemIdentity
}

func (s *StoryService) carriedItems(ctx context.Context, campaign, actor uuid.UUID) ([]carriedItem, error) {
	rows, err := s.db.Query(ctx, `SELECT id,name,quantity,equipped,rarity,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 ORDER BY created_at,id FOR UPDATE`, dbutil.ToPgtype(campaign), actor)
	if err != nil {
		return nil, fmt.Errorf("read the inventory: %w", err)
	}
	items, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (carriedItem, error) {
		var i carriedItem
		err := row.Scan(&i.id, &i.name, &i.quantity, &i.equipped, &i.rarity, &i.properties)
		i.identity = readItemIdentity(i.properties)
		return i, err
	})
	if err != nil {
		return nil, fmt.Errorf("read the inventory: %w", err)
	}
	return items, nil
}

// storyItemKeys are the properties of an item that the storyteller can take
// away: ordinary equipment, a spell component, a Potion of Healing or a story
// object, what Instant Summons leaves on an object and its sapphire, and the
// spells and readers of a spellbook. Any
// other rules property belongs to something the sheet keeps track of.
// magicItemKeys are the further ones of a magic item Edda plays.
var (
	storyItemKeys = []string{"srd521_id", "srd521_item", "srd521_acquisition", "value_gp", AmmunitionUnitKey, StoryItemKey, srd521.InstantSummonsObjectKey, srd521.InstantSummonsGemKey, srd521.WizardOwnerKey, srd521.BookSpellsKey, srd521.BookReadersKey}
	magicItemKeys = []string{"srd521_base", srd521.ItemResistanceKey, srd521.ItemChargesKey, srd521.ItemRechargedKey, srd521.ItemSpentKey, srd521.ItemDawnsKey, srd521.ItemRegeneratedKey, srd521.ItemReadyKey, srd521.ItemScrollKey, srd521.BookStudyKey, srd521.BookSpentKey}
)

// TakeItem removes an item the character gave away, used up or dropped.
func (s *StoryService) TakeItem(ctx context.Context, campaign, actor uuid.UUID, loss tools.ItemLoss) (map[string]any, error) {
	if _, err := s.storyCharacter(ctx, campaign, actor); err != nil {
		return nil, err
	}
	items, err := s.carriedItems(ctx, campaign, actor)
	if err != nil {
		return nil, err
	}
	if items = itemsNamed(items, loss.Name); len(items) == 0 {
		return nil, fmt.Errorf("the character has nothing called %q; use the name in their inventory", loss.Name)
	}
	kept, err := s.keptItems(ctx, campaign, actor, items)
	if err != nil {
		return nil, err
	}
	free, reason := 0, ""
	for _, item := range items {
		if kept[item.id] == "" {
			free += item.quantity
		} else {
			reason = kept[item.id]
		}
	}
	switch {
	case free == 0:
		return nil, errors.New(reason)
	case free < loss.Quantity && reason != "":
		return nil, fmt.Errorf("the character can part with only %d of them: %s", free, reason)
	case free < loss.Quantity:
		return nil, fmt.Errorf("the character has only %d of them", free)
	}
	left := loss.Quantity
	taken := []map[string]any{}
	for _, item := range items {
		if kept[item.id] != "" || left == 0 {
			continue
		}
		part := min(left, item.quantity)
		// The last one keeps its record, unowned.
		change, args := `player_character_id=NULL`, []any{item.id}
		if part < item.quantity {
			change, args = `quantity=quantity-$2`, append(args, part)
		}
		if _, err := s.db.Exec(ctx, `UPDATE items SET `+change+`,updated_at=clock_timestamp() WHERE id=$1`, args...); err != nil {
			return nil, fmt.Errorf("take %s: %w", item.name, err)
		}
		taken = append(taken, map[string]any{"item_id": item.id, "quantity": part, "properties": json.RawMessage(item.properties)})
		left -= part
	}
	name := items[0].name
	if err := s.itemReceipt(ctx, campaign, actor, uuid.New(), StoryItemLossReceipt, map[string]any{"name": name, "quantity": loss.Quantity, "taken": taken, "reason": loss.Reason}); err != nil {
		return nil, err
	}
	return map[string]any{"item_id": taken[0]["item_id"], "name": name, "quantity": loss.Quantity, "reason": loss.Reason}, nil
}

// keptItems says of each item that can't leave the character now, why.
func (s *StoryService) keptItems(ctx context.Context, campaign, actor uuid.UUID, items []carriedItem) (map[uuid.UUID]string, error) {
	transports, err := ReadTransports(ctx, s.db, campaign, true)
	if err != nil {
		return nil, fmt.Errorf("read animals and vehicles: %w", err)
	}
	gear, err := readGear(ctx, s.db, campaign, actor, true)
	if err != nil {
		return nil, fmt.Errorf("read the packs: %w", err)
	}
	holdings, err := readAmmoHoldings(ctx, s.db, campaign, actor)
	if err != nil {
		return nil, fmt.Errorf("read the ammunition: %w", err)
	}
	valuables, err := openRecords(ctx, s.db, campaign, RecordValuable, true)
	if err != nil {
		return nil, fmt.Errorf("read the valuables: %w", err)
	}
	kept := map[uuid.UUID]string{}
	for _, item := range items {
		var keys map[string]json.RawMessage
		_ = json.Unmarshal(item.properties, &keys)
		magic, isMagic := srd521.ReadMagicItem(item.properties)
		isMagic = isMagic && magic.Playable()
		ordinary := (item.rarity == "common" || isMagic) && !item.identity.Unreadable && !item.identity.Crafted
		for key := range keys {
			ordinary = ordinary && (slices.Contains(storyItemKeys, key) || isMagic && slices.Contains(magicItemKeys, key))
		}
		packed, err := BackpackItemReason(gear, item.id)
		if err != nil {
			return nil, err
		}
		carrier, stored := carrierOf(transports, item.id), AmmoHoldingReason(item.properties, item.id, holdings)
		switch {
		case item.identity.CoinRecord:
			kept[item.id] = "coins leave the purse only when the player pays; use ask_payment"
		case item.equipped:
			kept[item.id] = "the character wears or holds " + item.name + "; the player has to unequip it on the character sheet first"
		case carrier != nil:
			kept[item.id] = item.name + " is loaded on " + carrier.Title() + "; the player has to unload it on the character sheet first"
		case stored != "" || packed != "":
			kept[item.id] = item.name + " is packed away; the player has to take it out on the character sheet first"
		case slices.ContainsFunc(valuables, func(r EconomyRecord) bool { return r.Subject == item.id.String() }):
			kept[item.id] = item.name + " has a recorded value; the player sells it on the character sheet"
		case isMagic && magic.Attuned:
			kept[item.id] = "the character is attuned to " + item.name + "; the player has to end the attunement on the character sheet first"
		case !ordinary:
			kept[item.id] = "the rules engine keeps track of " + item.name + ", so it can't leave the character this way"
		}
	}
	return kept, nil
}
