package tools

import (
	"context"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestParseFightPlan(t *testing.T) {
	blocks := []FightStatBlock{{Slug: "wolf", Name: "Wolf", ChallengeRating: "1/4", XP: 50}}
	id := uuid.New()
	here := map[string]any{"npc_id": id.String(), "stat_block": "wolf"}
	fresh := map[string]any{"name": " Reed Wolf ", "description": "Thin and quick.", "stat_block": "wolf"}
	plan := func(distance any, light string, foes ...any) map[string]any {
		return map[string]any{"foes": foes, "distance_feet": distance, "light": light}
	}
	for name, tc := range map[string]struct {
		args map[string]any
		fail string
	}{
		"someone here and someone new": {plan(30.0, "dim", here, fresh), ""},
		"nobody":                       {plan(30.0, "dim"), "1 to 2 creatures"},
		"too many":                     {plan(30.0, "dim", fresh, fresh, fresh), "1 to 2 creatures"},
		"not an object":                {plan(30.0, "dim", "wolf"), "foes[0] must be an object"},
		"twice the same creature":      {plan(30.0, "dim", here, here), "foes[1] names the same creature twice"},
		"bad npc_id":                   {plan(30.0, "dim", map[string]any{"npc_id": "wolf", "stat_block": "wolf"}), "valid UUID"},
		"no description":               {plan(30.0, "dim", map[string]any{"name": "Wolf", "stat_block": "wolf"}), "a name and a description"},
		"unknown stat block":           {plan(30.0, "dim", map[string]any{"name": "Wyrm", "description": "Vast.", "stat_block": "wyrm"}), "listed stat blocks"},
		"too near":                     {plan(0.0, "dim", fresh), "from 5 to 80"},
		"too far":                      {plan(200.0, "dim", fresh), "from 5 to 80"},
		"darkness":                     {plan(30.0, "dark", fresh), "bright or dim"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := parseFightPlan(tc.args, blocks, 2)
			if tc.fail != "" {
				if err == nil || !strings.Contains(err.Error(), tc.fail) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil || got.DistanceFeet != 30 || got.Light != "dim" || got.Foes[0].NPCID != id || got.Foes[1].Name != "Reed Wolf" {
				t.Fatalf("plan = %+v, %v", got, err)
			}
		})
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
