package game

import (
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/rand"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/db"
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
	switch {
	case gift.From != uuid.Nil && len(gift.Spells) > 0:
		return s.storeFor(ctx, campaign, pc, gift)
	case gift.From != uuid.Nil:
		return s.takeBack(ctx, campaign, pc, gift)
	}
	receipt := uuid.New()
	name, itemType, rarity, description := gift.Name, string(domain.ItemTypeQuest), "common", &gift.Description
	properties, poisoned := map[string]any{StoryItemKey: true}, false
	magic, isMagic, err := srd521.MagicGiftNamed(cmp.Or(gift.Equipment, gift.Name))
	if err != nil {
		return nil, err
	}
	stores := isMagic && gift.Equipment != "" && magic.Item.StoresSpells()
	var written []string
	if !stores {
		if written, err = bookGift(gift); err != nil {
			return nil, err
		}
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
		// Nobody named what an item holds, or the planes of a cube's sides, so they are rolled.
		dice := rand.New(rand.NewSource(int64(binary.BigEndian.Uint64(receipt[8:])))) //nolint:gosec // The receipt is random.
		contents, err := magic.Item.Contents(dice)
		if err != nil {
			return nil, err
		}
		if len(contents) > 0 {
			maps.Copy(properties, contents)
			encoded, err := json.Marshal(properties)
			if err != nil {
				return nil, err
			}
			magic.Item, _ = srd521.ReadMagicItem(encoded)
		}
		if stores && len(gift.Spells) > 0 {
			if magic.Item.Stored, err = magic.Item.Found(gift.Spells); err != nil {
				return nil, err
			}
			properties[srd521.ItemStoredKey] = magic.Item.Stored
		}
		if poisoned = magic.Item.Family == srd521.PotionOfPoisonID; poisoned {
			// The character takes it for what it looks, smells and tastes like.
			name, properties = srd521.FalseHealing()
			rarity = "common"
		}
		if magic.Item.Family == srd521.ChokingDustID {
			// So does Identify.
			name, properties = srd521.FalseDust()
		}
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
		if poisoned {
			result["note"] = "this is the Potion of Poison. The character takes it for a Potion of Healing, and so does the player's sheet: hint at nothing until somebody drinks it or casts Identify on it"
		}
		if magic.Item.Family == srd521.ChokingDustID {
			result["note"] = "this is the Dust of Sneezing and Choking. The character takes it for a Dust of Disappearance, and so do the player's sheet and Identify: hint at nothing until somebody throws it"
		}
		if stores && len(gift.Spells) == 0 {
			result["note"] = "it holds no spell. Whoever finds one that was used before finds spells in it: name them in spells when you give it"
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
		return nil, errors.New("only a Ring of Spell Storing, an Ioun Stone of Reserve, a Spellbook, or a story object with a name and a description, holds spells")
	}
	return srd521.WizardBookSpells(gift.Spells)
}

// textNote says what the character needs to use a text with Wizard spells.
func textNote(pc domain.PlayerCharacter, sealed bool) string {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	switch {
	case json.Unmarshal(pc.Stats, &envelope) != nil || !envelope.Build.Is("wizard"):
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
	err := s.db.QueryRow(ctx, `UPDATE items SET player_character_id=$1,properties=properties-'`+ItemHolderKey+`',updated_at=clock_timestamp() WHERE id=(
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
	case !item.CastsSpells():
		return ""
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err == nil && srd521.CanAttuneTo(sheet, item.Family) != "" {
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
	// maxGivenPieces is how much magic ammunition one gift can hold: the larger of the
	// quantities the source gives.
	maxGivenPieces = 20
)

// magicGiftAllowed says why the storyteller can't give a magic item now. The
// source leaves treasure to the GM: these limits are Edda's own. A rarity
// starts at a character level, and the story gives at most as many permanent
// magic items as the character has levels.
func (s *StoryService) magicGiftAllowed(ctx context.Context, campaign uuid.UUID, pc domain.PlayerCharacter, gift srd521.MagicGift, quantity int) error {
	if harm := srd521.HarmsHolder(gift.Item.Family); harm != "" {
		return fmt.Errorf("%s. Let it lie where it is with place_object, or let a Fiend or an Undead carry it", harm)
	}
	if from := gift.FromLevel(); pc.Level < from {
		return fmt.Errorf("%s is %s: it is for characters of level %d or higher, and this one is level %d", gift.Item.Name, gift.Rarity(), from, pc.Level)
	}
	if !gift.Permanent() {
		most := maxGivenPotions
		if _, ammunition := gift.Item.Shot(); ammunition {
			most = maxGivenPieces
		}
		if quantity > most {
			return fmt.Errorf("give at most %d of %s at once", most, gift.Item.Name)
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
	return s.itemsWhere(ctx, `campaign_id=$1 AND player_character_id=$2`, db.ToPgUUID(campaign), actor)
}

// heldItems are the things that a person carries for the character.
func (s *StoryService) heldItems(ctx context.Context, campaign, holder uuid.UUID) ([]carriedItem, error) {
	return s.itemsWhere(ctx, `campaign_id=$1 AND player_character_id IS NULL AND properties->>'`+ItemHolderKey+`'=$2`, db.ToPgUUID(campaign), holder.String())
}

func (s *StoryService) itemsWhere(ctx context.Context, owned string, args ...any) ([]carriedItem, error) {
	rows, err := s.db.Query(ctx, `SELECT id,name,quantity,equipped,rarity,properties FROM items WHERE `+owned+` AND quantity>0 ORDER BY created_at,id FOR UPDATE`, args...)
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
	magicItemKeys = []string{"srd521_base", srd521.ItemResistanceKey, srd521.ItemSlaysKey, srd521.ItemPlanesKey, srd521.ItemPartsKey, srd521.ItemStoredKey, srd521.ItemAbsorbedKey, srd521.ItemChargesKey, srd521.ItemRechargedKey, srd521.ItemSpentKey, srd521.ItemDawnsKey, srd521.ItemRegeneratedKey, srd521.ItemReadyKey, srd521.ItemLeftKey, srd521.ItemLitKey, srd521.ItemScrollKey, srd521.BookStudyKey, srd521.BookSpentKey, srd521.FalsePotionKey, srd521.LampFuelKey, srd521.ItemSizeKey, srd521.ItemStrainKey, srd521.ItemControlKey}
)

// TakeItem removes an item the character gave away, used up or dropped.
func (s *StoryService) TakeItem(ctx context.Context, campaign, actor uuid.UUID, loss tools.ItemLoss) (map[string]any, error) {
	pc, err := s.storyCharacter(ctx, campaign, actor)
	if err != nil {
		return nil, err
	}
	holder := ""
	if loss.To != uuid.Nil {
		if holder, err = s.personHere(ctx, campaign, pc, loss.To, true); err != nil {
			return nil, err
		}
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
	items = slices.DeleteFunc(items, func(i carriedItem) bool { return kept[i.id] != "" })
	if holder != "" {
		// What a merchant's receipt proves of a Potion of Healing belongs to its buyer: it
		// becomes an ordinary one.
		for i, item := range items {
			bought, err := verifyPotionTrade(ctx, s.db, campaign, actor, item.id, item.properties)
			if err != nil {
				return nil, err
			}
			if bought {
				items[i].properties = []byte(`{"srd521_id":"potion-of-healing"}`)
			}
		}
	}
	taken, err := s.moveItems(ctx, items, loss.Quantity, uuid.Nil, loss.To)
	if err != nil {
		return nil, err
	}
	name := items[0].name
	operands := map[string]any{"name": name, "quantity": loss.Quantity, "taken": taken, "reason": loss.Reason}
	result := map[string]any{"item_id": taken[0]["item_id"], "name": name, "quantity": loss.Quantity, "reason": loss.Reason}
	if holder != "" {
		operands["holder"], result["person"] = loss.To, holder
	}
	if err := s.itemReceipt(ctx, campaign, actor, uuid.New(), StoryItemLossReceipt, operands); err != nil {
		return nil, err
	}
	return result, nil
}

// moveItems hands quantity of items to the character, or with a holder to a person who
// carries them for it, or to nobody. The last of a record keeps it; a part leaves it lowered.
func (s *StoryService) moveItems(ctx context.Context, items []carriedItem, quantity int, owner, holder uuid.UUID) ([]map[string]any, error) {
	var to *uuid.UUID
	if owner != uuid.Nil {
		to = &owner
	}
	moved := []map[string]any{}
	for _, item := range items {
		part := min(quantity, item.quantity)
		if part == 0 {
			break
		}
		properties, err := withHolder(item.properties, holder)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", item.name, err)
		}
		id := item.id
		if part == item.quantity {
			_, err = s.db.Exec(ctx, `UPDATE items SET player_character_id=$2,properties=$3,updated_at=clock_timestamp() WHERE id=$1`, id, to, properties)
		} else {
			if _, err = s.db.Exec(ctx, `UPDATE items SET quantity=quantity-$2,updated_at=clock_timestamp() WHERE id=$1`, id, part); err == nil && (to != nil || holder != uuid.Nil) {
				err = s.db.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,description,item_type,rarity,equipped,quantity,properties)
 SELECT campaign_id,$2,name,description,item_type,rarity,false,$4,$3 FROM items WHERE id=$1 RETURNING id`, item.id, to, properties, part).Scan(&id)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("hand over %s: %w", item.name, err)
		}
		moved = append(moved, map[string]any{"item_id": id, "quantity": part, "properties": json.RawMessage(item.properties)})
		quantity -= part
	}
	return moved, nil
}

// withHolder writes who carries an item for the character, or removes it.
func withHolder(properties []byte, holder uuid.UUID) ([]byte, error) {
	keys := map[string]json.RawMessage{}
	if len(properties) > 0 {
		if err := json.Unmarshal(properties, &keys); err != nil {
			return nil, err
		}
	}
	delete(keys, ItemHolderKey)
	if holder != uuid.Nil {
		encoded, err := json.Marshal(holder)
		if err != nil {
			return nil, err
		}
		keys[ItemHolderKey] = encoded
	}
	return json.Marshal(keys)
}

// personHere names somebody at the character's location. With alive they have to live: only
// the living take something to carry, but the dead can be searched.
func (s *StoryService) personHere(ctx context.Context, campaign uuid.UUID, pc domain.PlayerCharacter, id uuid.UUID, alive bool) (string, error) {
	var name string
	err := s.db.QueryRow(ctx, `SELECT name FROM npcs WHERE id=$1 AND campaign_id=$2 AND location_id=$3 AND (alive OR NOT $4)`, id, db.ToPgUUID(campaign), pc.CurrentLocationID, alive).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errors.New("nobody at the character's location has that id; use one from NPCs Present")
	}
	return name, err
}

// takeBack returns something that a person carries for the character.
func (s *StoryService) takeBack(ctx context.Context, campaign uuid.UUID, pc domain.PlayerCharacter, gift tools.ItemGift) (map[string]any, error) {
	holder, err := s.personHere(ctx, campaign, pc, gift.From, false)
	if err != nil {
		return nil, err
	}
	all, err := s.heldItems(ctx, campaign, gift.From)
	if err != nil {
		return nil, err
	}
	names := heldNames(all)
	items := itemsNamed(all, cmp.Or(gift.Equipment, gift.Name))
	has := 0
	for _, item := range items {
		has += item.quantity
	}
	switch {
	case len(names) == 0:
		return nil, fmt.Errorf("%s carries nothing for the character", holder)
	case has < gift.Quantity:
		return nil, fmt.Errorf("%s carries only this for the character: %s", holder, strings.Join(names, ", "))
	}
	moved, err := s.moveItems(ctx, items, gift.Quantity, pc.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}
	name := items[0].name
	if err := s.itemReceipt(ctx, campaign, pc.ID, uuid.New(), StoryItemReceipt, map[string]any{"item_id": moved[0]["item_id"], "name": name, "quantity": gift.Quantity, "taken": moved, "returned": true, "holder": gift.From, "reason": gift.Reason}); err != nil {
		return nil, err
	}
	return map[string]any{"item_id": moved[0]["item_id"], "name": name, "quantity": gift.Quantity, "person": holder, "reason": gift.Reason}, nil
}

// storeFor lets a person who is here cast spells into an item of the character's that
// stores them.
func (s *StoryService) storeFor(ctx context.Context, campaign uuid.UUID, pc domain.PlayerCharacter, gift tools.ItemGift) (map[string]any, error) {
	caster, err := s.personHere(ctx, campaign, pc, gift.From, true)
	if err != nil {
		return nil, err
	}
	all, err := s.carriedItems(ctx, campaign, pc.ID)
	if err != nil {
		return nil, err
	}
	name := cmp.Or(gift.Equipment, gift.Name)
	for _, item := range itemsNamed(all, name) {
		magic, ok := srd521.ReadMagicItem(item.properties)
		if !ok || !magic.StoresSpells() || item.quantity != 1 {
			continue
		}
		if magic.Stored, err = magic.Found(gift.Spells); err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(magic.Stored)
		if err != nil {
			return nil, err
		}
		if _, err := s.db.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,ARRAY[$1::text],$2::jsonb),updated_at=clock_timestamp() WHERE id=$3`, srd521.ItemStoredKey, encoded, item.id); err != nil {
			return nil, fmt.Errorf("cast into the %s: %w", item.name, err)
		}
		if err := s.itemReceipt(ctx, campaign, pc.ID, uuid.New(), StoryItemReceipt, map[string]any{"item_id": item.id, "name": item.name, "quantity": 1, "stored": json.RawMessage(encoded), "holder": gift.From, "reason": gift.Reason}); err != nil {
			return nil, err
		}
		return map[string]any{"item_id": item.id.String(), "name": item.name, "quantity": 1, "person": caster, "gives": magic.Gives(), "reason": gift.Reason}, nil
	}
	return nil, fmt.Errorf("the character carries no %s that stores spells", name)
}

// heldNames lists items with how many there are of each.
func heldNames(items []carriedItem) []string {
	var out []string
	for _, item := range items {
		if item.quantity > 1 {
			out = append(out, fmt.Sprintf("%s (x%d)", item.name, item.quantity))
		} else {
			out = append(out, item.name)
		}
	}
	return out
}

// ReadHeldItems lists by person what each carries for the character.
func ReadHeldItems(ctx context.Context, database statedb.DBTX, campaign uuid.UUID) (map[uuid.UUID][]string, error) {
	rows, err := database.Query(ctx, `SELECT properties->>'`+ItemHolderKey+`',name,quantity FROM items WHERE campaign_id=$1 AND player_character_id IS NULL AND quantity>0 AND properties ? '`+ItemHolderKey+`' ORDER BY created_at,id`, db.ToPgUUID(campaign))
	if err != nil {
		return nil, fmt.Errorf("read what companions carry: %w", err)
	}
	held := map[uuid.UUID][]carriedItem{}
	var holder string
	var item carriedItem
	if _, err := pgx.ForEachRow(rows, []any{&holder, &item.name, &item.quantity}, func() error {
		id, err := uuid.Parse(holder)
		held[id] = append(held[id], item)
		return err
	}); err != nil {
		return nil, fmt.Errorf("read what companions carry: %w", err)
	}
	out := make(map[uuid.UUID][]string, len(held))
	for id, items := range held {
		out[id] = heldNames(items)
	}
	return out, nil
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
		for key, value := range keys {
			ordinary = ordinary && (string(value) == "null" || slices.Contains(storyItemKeys, key) || isMagic && slices.Contains(magicItemKeys, key))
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
