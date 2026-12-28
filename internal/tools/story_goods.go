package tools

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	// MaxOfferedGoods is how many things one place can sell, and how many it can
	// buy.
	MaxOfferedGoods = 20
	// MaxGivenItems is how many of one item a gift can hold, and MaxGivenPieces
	// how many pieces of ammunition.
	MaxGivenItems  = 10
	MaxGivenPieces = 50

	goodsNameLimit        = 80
	goodsDescriptionLimit = 500
)

// GoodsOffer names what the people at a place sell and what they would buy.
type GoodsOffer struct{ Sells, Buys []string }

// ItemGift is something the character receives: listed equipment, or an object
// that matters only to the story.
type ItemGift struct {
	Equipment         string
	Name, Description string
	// Spells are the Wizard spells written in a text or in another Wizard's
	// spellbook, or the ones in an item that stores spells.
	Spells   []string
	Quantity int
	// From is the person who hands back what it carries for the character.
	From   uuid.UUID
	Reason string
}

// ItemLoss is something the character gives away, uses up or drops.
type ItemLoss struct {
	Name     string
	Quantity int
	// To is the person who carries it for the character from now on.
	To     uuid.UUID
	Reason string
}

// MagicEnd names a lasting spell of the character that the story ends. Which
// tells two of the same spell apart.
type MagicEnd struct{ Spell, Which, Reason string }

// GoodsKeeper trades and hands over items within the limits of the rules
// engine, and ends the spells it keeps for the storyteller.
type GoodsKeeper interface {
	AskPayment(ctx context.Context, campaign, actor uuid.UUID, coins srd521.Coins, label string) (map[string]any, error)
	OfferGoods(ctx context.Context, campaign, actor uuid.UUID, offer GoodsOffer) (map[string]any, error)
	GiveItem(ctx context.Context, campaign, actor uuid.UUID, gift ItemGift) (map[string]any, error)
	TakeItem(ctx context.Context, campaign, actor uuid.UUID, loss ItemLoss) (map[string]any, error)
	EndMagic(ctx context.Context, campaign, actor uuid.UUID, end MagicEnd) (map[string]any, error)
}

// AskPaymentTool returns the ask_payment tool definition and JSON schema.
func AskPaymentTool() llm.Tool {
	properties := coinProperties()
	properties["label"] = map[string]any{"type": "string", "maxLength": goodsNameLimit, "description": "What the coins are for, in a few words, such as the ferry crossing. The player sees it."}
	return llm.Tool{
		Name:        domain.AskPaymentTool,
		Description: "Ask the player to pay an exact price, when the character agrees to pay for a service, a meal, a bribe, a toll or anything that offer_goods can't sell. The player pays on their character sheet, or doesn't. It replaces a payment you asked for before, and it lasts until your next turn unless you ask again. The coins name the price; the player can pay it with any coins.",
		Parameters: map[string]any{
			"type": "object", "properties": properties, "required": []string{"label"}, "additionalProperties": false,
		},
	}
}

// OfferGoodsTool returns the offer_goods tool definition and JSON schema.
func OfferGoodsTool() llm.Tool {
	names := func(description string) map[string]any {
		return map[string]any{"type": "array", "maxItems": MaxOfferedGoods, "items": map[string]any{"type": "string"}, "description": description}
	}
	return llm.Tool{
		Name:        domain.OfferGoodsTool,
		Description: "Set what the people at the character's location sell and buy. The player buys and sells on their character sheet, at the price in the equipment list, or half of it for what the character sells. A spell component with a price can be sold too, named with its worth, such as Diamond (300 GP). The character sells a gem or art object, such as a pearl, for its full value. The offer stays at this location until you change it: each call replaces the whole list, and two empty lists close the shop. Magic items can't be offered.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"sells": names("What the character can buy here, by its name in the SRD equipment list, such as Longsword, Torch, Rope, Rations, Arrows or Thieves' Tools, or a spell component, such as Incense (10 GP)."),
				"buys":  names("What someone here would buy from the character, by the name in the character's inventory or in the equipment list."),
			},
			"required":             []string{"sells", "buys"},
			"additionalProperties": false,
		},
	}
}

// GiveItemTool returns the give_item tool definition and JSON schema.
func GiveItemTool() llm.Tool {
	return llm.Tool{
		Name:        domain.GiveItemTool,
		Description: "Put an item in the character's inventory, when they actually take or accept it. Give either equipment, for a thing in the SRD equipment list, a spell component with its worth, a Potion of Healing or one of the magic items it names, or name and description, for an object that matters only to the story, such as a letter or a key. A story object has no effect in the rules. A text can hold Wizard spells for a Wizard to copy: name them in spells. Give the equipment Spellbook with spells for another Wizard's spellbook, and without spells to give the character's own lost spellbook back. A magic item is a rare find or a great reward: uncommon ones from level 1, rare from level 5, very rare from level 11 and legendary from level 17, and at most one lasting magic item for each character level. When a person hands back something that it carries for the character, give from and the item's name alone. A Ring of Spell Storing or an Ioun Stone of Reserve that somebody used before holds spells: name them in spells, up to 4 levels in the ring and 1 to 4 in the stone. When a person present casts spells into the one that the character has, give from, its name and the spells.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"equipment":   map[string]any{"type": "string", "description": "The item's name in the SRD equipment list, such as Dagger, Torch, Arrows or Healer's Kit, a spell component, such as Pearl (100 GP), or a magic item: " + srd521.PlayedMagicItems() + "."},
				"name":        map[string]any{"type": "string", "maxLength": goodsNameLimit, "description": "What a story object is called."},
				"description": map[string]any{"type": "string", "maxLength": goodsDescriptionLimit, "description": "What a story object looks like and says. The player can read it."},
				"spells":      map[string]any{"type": "array", "maxItems": srd521.BookSpellsMax, "items": map[string]any{"type": "string"}, "description": "The Wizard spells of level 1 or higher that a story object, such as a page of notes, or a Spellbook holds. Or the spells in a Ring of Spell Storing or an Ioun Stone of Reserve, each with its level when that is higher than the spell's own, such as Fireball (level 4)."},
				"quantity":    map[string]any{"type": "integer", "minimum": 1, "description": fmt.Sprintf("How many, 1 by default: at most %d, or %d pieces of ammunition.", MaxGivenItems, MaxGivenPieces)},
				"from":        map[string]any{"type": "string", "description": "The id of the person present who hands back something it carries for the character, as NPCs Present lists it. With spells, the person who casts them into the character's own Ring of Spell Storing or Ioun Stone of Reserve. Leave it out for anything else."},
				"reason":      map[string]any{"type": "string", "description": "Where it comes from, in a few words. The player sees it."},
			},
			"required":             []string{"reason"},
			"additionalProperties": false,
		},
	}
}

// TakeItemTool returns the take_item tool definition and JSON schema.
func TakeItemTool() llm.Tool {
	return llm.Tool{
		Name:        domain.TakeItemTool,
		Description: "Remove an item from the character's inventory, only when the player's own message gives it away, uses it up, leaves it behind or drops it. When a companion will carry it, name that person in to: a companion with a Potion of Healing gives it to the character in a fight. Never use it for a theft, a loss or a price that the player didn't choose, or for something the character sheet uses up itself, such as ammunition and potions.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"name":     map[string]any{"type": "string", "description": "The item's name in the character's inventory."},
				"quantity": map[string]any{"type": "integer", "minimum": 1, "description": "How many, 1 by default."},
				"to":       map[string]any{"type": "string", "description": "The id of a person present who carries it for the character from now on. Leave it out when the item is gone for good."},
				"reason":   map[string]any{"type": "string", "description": "Where it goes, in a few words. The player sees it."},
			},
			"required":             []string{"name", "reason"},
			"additionalProperties": false,
		},
	}
}

// EndMagicTool returns the end_magic tool definition and JSON schema.
func EndMagicTool() llm.Tool {
	return llm.Tool{
		Name:        domain.EndMagicTool,
		Description: "End a spell that the Magic lines of the Player Character section say the character has cast, when what happens in the story ends it: the servant is destroyed, the character leaves the dome, somebody dispels the lock, a creature has done what a suggestion asked of it, somebody shakes a sleeper awake, what the character named to end an Imprisonment happens, overgrown plants are cut down or burned. Use it only for what the Magic line itself or a Dispel Magic ends. It also ends a curse on the character that a Magic line names, when somebody else in the story casts Remove Curse or Greater Restoration on them, and it says that a body a Wight killed, which a Magic line names, is burned or destroyed. Time running out needs no call.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"spell":  map[string]any{"type": "string", "description": "The spell's name, such as Unseen Servant, or the curse's name from its Magic line."},
				"which":  map[string]any{"type": "string", "description": "A few words of the quoted text in its Magic line, when the character has cast the same spell more than once. For a spell that holds creatures, such as a charm, a suggestion or Sleep, the name of a creature it holds: the spell ends on that creature alone. For Astral Projection also “Name's body” when that body drops to 0 Hit Points, or “Name's cord” when an effect says that it cuts the silver cord."},
				"reason": map[string]any{"type": "string", "description": "What ended it, in a few words. The player sees it."},
			},
			"required":             []string{"spell", "reason"},
			"additionalProperties": false,
		},
	}
}

// RegisterStoryGoods registers ask_payment, offer_goods, give_item, take_item
// and end_magic.
func RegisterStoryGoods(reg *Registry, keeper GoodsKeeper) error {
	if keeper == nil {
		return errors.New("the goods tools need a store")
	}
	register := func(tool llm.Tool, narrative string, run func(ctx context.Context, campaign, actor uuid.UUID, args map[string]any) (map[string]any, error)) error {
		return reg.Register(tool, func(ctx context.Context, args map[string]any) (*ToolResult, error) {
			campaign, actor, err := storyActor(ctx, tool.Name)
			if err != nil {
				return nil, err
			}
			data, err := run(ctx, campaign, actor, args)
			if err != nil {
				return nil, err
			}
			return &ToolResult{Success: true, Data: data, Narrative: narrative}, nil
		})
	}
	return errors.Join(
		register(AskPaymentTool(), "A payment is asked.", func(ctx context.Context, campaign, actor uuid.UUID, args map[string]any) (map[string]any, error) {
			coins, err := parseCoins(args)
			if err != nil {
				return nil, err
			}
			label, err := parseStringArg(args, "label")
			if err != nil {
				return nil, err
			}
			data, err := keeper.AskPayment(ctx, campaign, actor, coins, label)
			if err == nil {
				data["next"] = "Nothing is paid yet. End your reply where the price is named, and leave what the character does open."
			}
			return data, err
		}),
		register(OfferGoodsTool(), "The goods on offer change.", func(ctx context.Context, campaign, actor uuid.UUID, args map[string]any) (map[string]any, error) {
			offer, err := parseGoodsOffer(args)
			if err != nil {
				return nil, err
			}
			data, err := keeper.OfferGoods(ctx, campaign, actor, offer)
			if err == nil {
				data["next"] = "The player trades on their character sheet at these prices. Nothing has changed hands yet."
			}
			return data, err
		}),
		register(GiveItemTool(), "The character receives an item.", func(ctx context.Context, campaign, actor uuid.UUID, args map[string]any) (map[string]any, error) {
			gift, err := parseItemGift(args)
			if err != nil {
				return nil, err
			}
			return keeper.GiveItem(ctx, campaign, actor, gift)
		}),
		register(TakeItemTool(), "The character parts with an item.", func(ctx context.Context, campaign, actor uuid.UUID, args map[string]any) (map[string]any, error) {
			loss, err := parseItemLoss(args)
			if err != nil {
				return nil, err
			}
			return keeper.TakeItem(ctx, campaign, actor, loss)
		}),
		register(EndMagicTool(), "A spell ends.", func(ctx context.Context, campaign, actor uuid.UUID, args map[string]any) (map[string]any, error) {
			end := MagicEnd{Which: strings.TrimSpace(optionalText(args, "which"))}
			var err error
			if end.Spell, err = parseStringArg(args, "spell"); err != nil {
				return nil, err
			}
			if end.Reason, err = parseReason(args); err != nil {
				return nil, err
			}
			return keeper.EndMagic(ctx, campaign, actor, end)
		}),
	)
}

func parseGoodsOffer(args map[string]any) (GoodsOffer, error) {
	var offer GoodsOffer
	for _, list := range []struct {
		key   string
		names *[]string
	}{{"sells", &offer.Sells}, {"buys", &offer.Buys}} {
		raw, ok := args[list.key].([]any)
		if !ok && args[list.key] != nil || len(raw) > MaxOfferedGoods {
			return offer, fmt.Errorf("%s must be a list of at most %d names", list.key, MaxOfferedGoods)
		}
		for i, item := range raw {
			name, ok := item.(string)
			if name = strings.TrimSpace(name); !ok || !printable(name, goodsNameLimit) {
				return offer, fmt.Errorf("%s[%d] must be the name of an item", list.key, i)
			}
			*list.names = append(*list.names, name)
		}
	}
	return offer, nil
}

func parseItemGift(args map[string]any) (ItemGift, error) {
	gift := ItemGift{Quantity: 1}
	for key, field := range map[string]*string{"equipment": &gift.Equipment, "name": &gift.Name, "description": &gift.Description} {
		*field = strings.TrimSpace(optionalText(args, key))
	}
	var err error
	if gift.Reason, err = parseReason(args); err != nil {
		return gift, err
	}
	if gift.Quantity, err = parseQuantity(args); err != nil {
		return gift, err
	}
	if gift.From, err = parsePerson(args, "from"); err != nil {
		return gift, err
	}
	if gift.From != uuid.Nil {
		if (gift.Equipment == "") == (gift.Name == "") || gift.Description != "" {
			return gift, errors.New("give only the item's name for something that a person hands back or casts a spell into")
		}
		if args["spells"] == nil {
			return gift, nil
		}
	}
	raw, ok := args["spells"].([]any)
	if !ok && args["spells"] != nil || len(raw) > srd521.BookSpellsMax {
		return gift, fmt.Errorf("spells must be a list of at most %d names", srd521.BookSpellsMax)
	}
	for i, item := range raw {
		name, ok := item.(string)
		if name = strings.TrimSpace(name); !ok || !printable(name, goodsNameLimit) {
			return gift, fmt.Errorf("spells[%d] must be the name of a spell", i)
		}
		gift.Spells = append(gift.Spells, name)
	}
	if len(gift.Spells) > 0 && gift.Quantity != 1 {
		return gift, errors.New("give one thing that holds spells at a time")
	}
	switch {
	case gift.From != uuid.Nil:
		return gift, nil
	case gift.Equipment != "" && gift.Name == "" && gift.Description == "":
		return gift, nil
	case gift.Equipment != "" || gift.Name == "" || gift.Description == "":
		return gift, errors.New("give either equipment, or a name and a description")
	case !printable(gift.Name, goodsNameLimit):
		return gift, fmt.Errorf("name must be at most %d printable characters", goodsNameLimit)
	case utf8.RuneCountInString(gift.Description) > goodsDescriptionLimit:
		return gift, fmt.Errorf("description must be at most %d characters", goodsDescriptionLimit)
	case gift.Quantity > MaxGivenItems:
		return gift, fmt.Errorf("give at most %d of a story object", MaxGivenItems)
	}
	return gift, nil
}

func parseItemLoss(args map[string]any) (ItemLoss, error) {
	loss := ItemLoss{}
	var err error
	if loss.Name, err = parseStringArg(args, "name"); err != nil {
		return loss, err
	}
	if loss.Reason, err = parseReason(args); err != nil {
		return loss, err
	}
	if loss.To, err = parsePerson(args, "to"); err != nil {
		return loss, err
	}
	loss.Quantity, err = parseQuantity(args)
	return loss, err
}

// parsePerson reads the id of a person, or uuid.Nil when none is named.
func parsePerson(args map[string]any, key string) (uuid.UUID, error) {
	if optionalText(args, key) == "" {
		return uuid.Nil, nil
	}
	id, err := parseUUIDArg(args, key)
	if err != nil {
		return id, fmt.Errorf("%w: the id of somebody in NPCs Present", err)
	}
	return id, nil
}

func parseQuantity(args map[string]any) (int, error) {
	if args["quantity"] == nil {
		return 1, nil
	}
	quantity, err := parseIntArg(args, "quantity")
	if err == nil && quantity < 1 {
		err = errors.New("quantity must be at least 1")
	}
	return quantity, err
}

func printable(text string, limit int) bool {
	return text != "" && utf8.RuneCountInString(text) <= limit && strings.IndexFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}
