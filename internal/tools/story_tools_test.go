package tools

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestParseFightPlan(t *testing.T) {
	id := uuid.New()
	here := map[string]any{"npc_id": id.String(), "stat_block": "wolf"}
	fresh := map[string]any{"name": " Reed Wolf ", "description": "Thin and quick.", "stat_block": "Giant Wolf Spider"}
	plan := func(distance any, light string, foes ...any) map[string]any {
		return map[string]any{"foes": foes, "distance_feet": distance, "light": light}
	}
	beside := func(allies any, foes ...any) map[string]any {
		args := plan(30.0, "dim", foes...)
		args["allies"] = allies
		return args
	}
	trained := func(block, skill string) map[string]any {
		return map[string]any{"name": "Harl", "description": "Tall.", "stat_block": block, "training": skill}
	}
	water := func(value any) map[string]any {
		args := plan(30.0, "dim", here, fresh)
		args["underwater"] = value
		return args
	}
	for name, tc := range map[string]struct {
		args map[string]any
		fail string
	}{
		"underwater":                   {water("strong-current"), ""},
		"in another water":             {water("lava"), "underwater must be calm or strong-current, or left out"},
		"a trained wolf":               {plan(30.0, "dim", here, trained("wolf", "athletics")), "foes[1].training is only for a commoner"},
		"two skills":                   {plan(30.0, "dim", here, trained("commoner", "athletics, stealth")), "choose one of acrobatics, animal-handling, arcana"},
		"nobody beside the character":  {beside([]any{}, here, fresh), ""},
		"allies that are not a list":   {beside("Bram", here), "a list of at most 1"},
		"too many allies":              {beside([]any{fresh, fresh}, here), "a list of at most 1"},
		"on both sides":                {beside([]any{here}, here), "allies[0] names the same creature twice"},
		"an ally without a stat block": {beside([]any{map[string]any{"npc_id": id.String()}}, fresh), "allies[0].stat_block"},
		"someone here and someone new": {plan(30.0, "dim", here, fresh), ""},
		"nobody":                       {plan(30.0, "dim"), "1 to 2 creatures"},
		"too many":                     {plan(30.0, "dim", fresh, fresh, fresh), "1 to 2 creatures"},
		"not an object":                {plan(30.0, "dim", "wolf"), "foes[0] must be an object"},
		"twice the same creature":      {plan(30.0, "dim", here, here), "foes[1] names the same creature twice"},
		"bad npc_id":                   {plan(30.0, "dim", map[string]any{"npc_id": "wolf", "stat_block": "wolf"}), "valid UUID"},
		"no description":               {plan(30.0, "dim", map[string]any{"name": "Wolf", "stat_block": "wolf"}), "a name and a description"},
		"unknown stat block":           {plan(30.0, "dim", map[string]any{"name": "Wyrm", "description": "Vast.", "stat_block": "wyrm"}), "no stat block called wyrm"},
		"a kind of creature":           {plan(30.0, "dim", map[string]any{"name": "Snik", "description": "Small.", "stat_block": "Goblin"}), "It has these: Goblin Boss, Goblin Minion, Goblin Warrior."},
		"too near":                     {plan(0.0, "dim", fresh), "from 5 to 80"},
		"too far":                      {plan(200.0, "dim", fresh), "from 5 to 80"},
		"darkness":                     {plan(30.0, "dark", fresh), "bright or dim"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := parseFightPlan(tc.args, 2, 1)
			if tc.fail != "" {
				if err == nil || !strings.Contains(err.Error(), tc.fail) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil || got.DistanceFeet != 30 || got.Light != "dim" || got.Foes[0].NPCID != id || got.Foes[0].StatBlock != "wolf" ||
				got.Foes[1].Name != "Reed Wolf" || got.Foes[1].StatBlock != "giant-wolf-spider" || (got.Water == srd521.StrongCurrent) != (name == "underwater") {
				t.Fatalf("plan = %+v, %v", got, err)
			}
		})
	}
}

func TestParseFightAllies(t *testing.T) {
	id := uuid.New()
	got, err := parseFightPlan(map[string]any{
		"foes":   []any{map[string]any{"name": "Reed Wolf", "description": "Thin.", "stat_block": "wolf"}},
		"allies": []any{map[string]any{"npc_id": id.String(), "stat_block": "commoner", "training": "Animal Handling"}}, "distance_feet": 30.0, "light": "dim",
	}, 2, 1)
	if err != nil || len(got.Foes) != 1 || len(got.Allies) != 1 || got.Allies[0].NPCID != id || got.Allies[0].StatBlock != "commoner" || got.Allies[0].Training != "animal-handling" || got.Foes[0].Training != "" {
		t.Fatalf("plan = %+v, %v", got, err)
	}
}

func TestStatBlockList(t *testing.T) {
	got := statBlockList([]FightStatBlock{{"Adult Red Dragon", "17", 18000}, {"Bandit", "1/8", 25}, {"Guard", "1/8", 25}, {"Bat", "0", 10}})
	if want := "\nCR 0 (10 XP): Bat\nCR 1/8 (25 XP): Bandit, Guard\nCR 17 (18000 XP): Adult Red Dragon"; got != want {
		t.Fatalf("list = %q", got)
	}
}

func TestParseExperienceGrant(t *testing.T) {
	id := uuid.NewString()
	for name, tc := range map[string]struct {
		args map[string]any
		ok   bool
	}{
		"quest":           {map[string]any{"quest_id": id, "reward": "high"}, true},
		"creatures":       {map[string]any{"npc_ids": []any{id, uuid.NewString()}}, true},
		"nothing":         {map[string]any{"reward": "high"}, false},
		"both":            {map[string]any{"quest_id": id, "reward": "low", "npc_ids": []any{id}}, false},
		"no reward":       {map[string]any{"quest_id": id}, false},
		"a number":        {map[string]any{"quest_id": id, "reward": "5000"}, false},
		"one twice":       {map[string]any{"npc_ids": []any{id, id}}, false},
		"not a creature":  {map[string]any{"npc_ids": []any{"wolf"}}, false},
		"no creatures":    {map[string]any{"npc_ids": []any{}}, false},
		"malformed quest": {map[string]any{"quest_id": "ferryman", "reward": "low"}, false},
	} {
		if _, err := parseExperienceGrant(tc.args); (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestParseCoins(t *testing.T) {
	coins, err := parseCoins(map[string]any{"gp": 5.0, "sp": 3.0})
	if err != nil || coins != (srd521.Coins{GP: 5, SP: 3}) {
		t.Fatalf("coins = %+v, %v", coins, err)
	}
	for name, args := range map[string]map[string]any{
		"none": {}, "zero": {"gp": 0.0}, "negative": {"gp": 5.0, "sp": -3.0}, "part of a coin": {"gp": 1.5},
	} {
		if _, err := parseCoins(args); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// The sheet tools need a character to act on.
func TestStoryActor(t *testing.T) {
	campaign, actor := uuid.New(), uuid.New()
	ctx := WithCurrentCampaignID(context.Background(), campaign)
	if _, _, err := storyActor(ctx, domain.GiveCoinsTool); err == nil {
		t.Fatal("coins need a character")
	}
	gotCampaign, gotActor, err := storyActor(WithCurrentPlayerCharacterID(ctx, actor), domain.GiveCoinsTool)
	if err != nil || gotCampaign != campaign || gotActor != actor {
		t.Fatalf("%s %s %v", gotCampaign, gotActor, err)
	}
}

func TestParseGoods(t *testing.T) {
	long := strings.Repeat("x", goodsNameLimit+1)
	many := make([]any, MaxOfferedGoods+1)
	for i := range many {
		many[i] = "Torch"
	}
	for name, tc := range map[string]struct {
		args map[string]any
		ok   bool
	}{
		"both lists":    {map[string]any{"sells": []any{" Torch "}, "buys": []any{"Dagger"}}, true},
		"closing":       {map[string]any{"sells": []any{}, "buys": []any{}}, true},
		"one list":      {map[string]any{"sells": []any{"Torch"}}, true},
		"not a list":    {map[string]any{"sells": "Torch"}, false},
		"not a name":    {map[string]any{"sells": []any{4.0}}, false},
		"an empty name": {map[string]any{"buys": []any{" "}}, false},
		"a long name":   {map[string]any{"buys": []any{long}}, false},
		"too many":      {map[string]any{"sells": many}, false},
	} {
		offer, err := parseGoodsOffer(tc.args)
		if (err == nil) != tc.ok || name == "both lists" && (offer.Sells[0] != "Torch" || offer.Buys[0] != "Dagger") {
			t.Errorf("%s: %+v, %v", name, offer, err)
		}
	}
	manySpells := slices.Repeat([]any{"Web"}, srd521.BookSpellsMax+1)
	for name, tc := range map[string]struct {
		args map[string]any
		ok   bool
	}{
		"equipment":        {map[string]any{"equipment": "Dagger", "reason": "A gift"}, true},
		"story object":     {map[string]any{"name": "Letter", "description": "Sealed.", "quantity": 10.0, "reason": "Found"}, true},
		"both":             {map[string]any{"equipment": "Dagger", "name": "Letter", "description": "Sealed.", "reason": "Found"}, false},
		"neither":          {map[string]any{"reason": "Found"}, false},
		"no description":   {map[string]any{"name": "Letter", "reason": "Found"}, false},
		"no reason":        {map[string]any{"equipment": "Dagger"}, false},
		"none of it":       {map[string]any{"equipment": "Dagger", "quantity": 0.0, "reason": "Found"}, false},
		"too many letters": {map[string]any{"name": "Letter", "description": "Sealed.", "quantity": 11.0, "reason": "Found"}, false},
		"a long name":      {map[string]any{"name": long, "description": "Sealed.", "reason": "Found"}, false},
		"spells in notes":  {map[string]any{"name": "Page", "description": "Burned.", "spells": []any{" Web "}, "reason": "Found"}, true},
		"a spellbook":      {map[string]any{"equipment": "Spellbook", "spells": []any{"Web", "Haste"}, "reason": "Found"}, true},
		"spells as text":   {map[string]any{"equipment": "Spellbook", "spells": "Web", "reason": "Found"}, false},
		"an unnamed spell": {map[string]any{"equipment": "Spellbook", "spells": []any{" "}, "reason": "Found"}, false},
		"too many spells":  {map[string]any{"equipment": "Spellbook", "spells": manySpells, "reason": "Found"}, false},
		"two texts":        {map[string]any{"name": "Page", "description": "Burned.", "spells": []any{"Web"}, "quantity": 2.0, "reason": "Found"}, false},
	} {
		gift, err := parseItemGift(tc.args)
		if (err == nil) != tc.ok || name == "equipment" && gift.Quantity != 1 || name == "spells in notes" && !slices.Equal(gift.Spells, []string{"Web"}) {
			t.Errorf("give %s: %+v, %v", name, gift, err)
		}
	}
	loss, err := parseItemLoss(map[string]any{"name": "Torch", "quantity": 2.0, "reason": "Left for the ferryman"})
	if err != nil || loss != (ItemLoss{Name: "Torch", Quantity: 2, Reason: "Left for the ferryman"}) {
		t.Errorf("take: %+v, %v", loss, err)
	}
	// A companion carries a thing, and hands it back by its name alone.
	mara := uuid.New()
	if loss, err := parseItemLoss(map[string]any{"name": "Torch", "to": " " + mara.String() + " ", "reason": "She lights the way"}); err != nil || loss.To != mara {
		t.Errorf("hand over: %+v, %v", loss, err)
	}
	if gift, err := parseItemGift(map[string]any{"name": "Torch", "from": mara.String(), "reason": "She hands it back"}); err != nil || gift.From != mara || gift.Name != "Torch" {
		t.Errorf("take back: %+v, %v", gift, err)
	}
	// Or somebody who is there casts spells into a ring that the character has.
	if gift, err := parseItemGift(map[string]any{"name": "Ring of Spell Storing", "spells": []any{"Web"}, "from": mara.String(), "reason": "For the road"}); err != nil || gift.From != mara || !slices.Equal(gift.Spells, []string{"Web"}) {
		t.Errorf("spells cast into a ring: %+v, %v", gift, err)
	}
	for name, args := range map[string]map[string]any{
		"a name for a person": {"name": "Torch", "from": "Mara", "reason": "Back"},
		"nobody":              {"name": "Torch", "from": uuid.Nil.String(), "reason": "Back"},
		"both names":          {"equipment": "Torch", "name": "Torch", "from": mara.String(), "reason": "Back"},
		"with a description":  {"name": "Torch", "description": "Lit.", "from": mara.String(), "reason": "Back"},
		"spells and no name":  {"spells": []any{"Web"}, "from": mara.String(), "reason": "Back"},
	} {
		if gift, err := parseItemGift(args); err == nil {
			t.Errorf("take back %s was accepted: %+v", name, gift)
		}
	}
	for name, args := range map[string]map[string]any{
		"a name for a person": {"name": "Torch", "to": "Mara", "reason": "Hers"},
		"nothing":             {"reason": "Lost"}, "no reason": {"name": "Torch"}, "a negative number": {"name": "Torch", "quantity": -1.0, "reason": "Lost"},
	} {
		if _, err := parseItemLoss(args); err == nil {
			t.Errorf("take %s was accepted", name)
		}
	}
}
