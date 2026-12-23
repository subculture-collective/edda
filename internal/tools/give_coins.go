package tools

import (
	"context"
	"errors"
	"fmt"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// coinReasonLimit keeps the reason short enough for a client's event line.
const coinReasonLimit = 200

// CoinGiver puts coins in the character's purse.
type CoinGiver interface {
	GiveCoins(ctx context.Context, campaign, actor uuid.UUID, coins srd521.Coins, reason string) (map[string]any, error)
}

// GiveCoinsTool returns the give_coins tool definition and JSON schema.
func GiveCoinsTool() llm.Tool {
	count := func(name string) map[string]any {
		return map[string]any{"type": "integer", "minimum": 0, "description": "How many " + name + "."}
	}
	return llm.Tool{
		Name:        domain.GiveCoinsTool,
		Description: "Put coins in the character's purse, when they take coins they found or accept coins they are paid. It never takes coins away: the player pays on their character sheet. Call it at most once per turn.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"cp":     count("Copper Pieces"),
				"sp":     count("Silver Pieces, worth 10 CP each"),
				"ep":     count("Electrum Pieces, worth 5 SP each"),
				"gp":     count("Gold Pieces, worth 10 SP each"),
				"pp":     count("Platinum Pieces, worth 10 GP each"),
				"reason": map[string]any{"type": "string", "description": "Where the coins come from, in a few words. The player sees it."},
			},
			"required":             []string{"reason"},
			"additionalProperties": false,
		},
	}
}

// RegisterGiveCoins registers the give_coins tool and handler.
func RegisterGiveCoins(reg *Registry, giver CoinGiver) error {
	if giver == nil {
		return errors.New("give_coins needs a store")
	}
	return reg.Register(GiveCoinsTool(), func(ctx context.Context, args map[string]any) (*ToolResult, error) {
		campaign, actor, err := storyActor(ctx, domain.GiveCoinsTool)
		if err != nil {
			return nil, err
		}
		coins, err := parseCoins(args)
		if err != nil {
			return nil, err
		}
		reason, err := parseStringArg(args, "reason")
		if err != nil {
			return nil, err
		}
		if utf8.RuneCountInString(reason) > coinReasonLimit {
			return nil, fmt.Errorf("reason must be at most %d characters", coinReasonLimit)
		}
		data, err := giver.GiveCoins(ctx, campaign, actor, coins, reason)
		if err != nil {
			return nil, err
		}
		data["next"] = "The coins are in the purse now. Tell the player how many they are."
		return &ToolResult{Success: true, Data: data, Narrative: "The character receives coins."}, nil
	})
}

func parseCoins(args map[string]any) (srd521.Coins, error) {
	var coins srd521.Coins
	for _, c := range []struct {
		key   string
		count *int64
	}{{"cp", &coins.CP}, {"sp", &coins.SP}, {"ep", &coins.EP}, {"gp", &coins.GP}, {"pp", &coins.PP}} {
		if args[c.key] == nil {
			continue
		}
		n, err := parseIntArg(args, c.key)
		if err != nil {
			return coins, err
		}
		*c.count = int64(n)
	}
	if err := coins.Validate(); err != nil {
		return coins, err
	}
	if coins.IsZero() {
		return coins, errors.New("name at least one coin")
	}
	return coins, nil
}
