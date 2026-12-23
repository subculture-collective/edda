package tools

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestRequestCheck(t *testing.T) {
	actor := uuid.New()
	ctx := WithCurrentPlayerCharacterID(context.Background(), actor)
	args := func(kind, ability, skill string, dc any, reason string) map[string]any {
		return map[string]any{"kind": kind, "ability": ability, "skill": skill, "dc": dc, "reason": reason}
	}
	for _, tc := range []struct {
		name          string
		args          map[string]any
		ability, fail string
	}{
		{"skill", args("ability-check", "", "sleight-of-hand", 15, "Palm the key"), "dexterity", ""},
		{"a skill keeps its usual ability", args("ability-check", "strength", "stealth", 15, "Creep"), "dexterity", ""},
		{"plain check", args("ability-check", "strength", "", 10, "Lift the gate"), "strength", ""},
		{"save", args("saving-throw", "wisdom", "", 13, "Resist"), "wisdom", ""},
		{"save with a skill", args("saving-throw", "wisdom", "insight", 13, "Resist"), "", "not a skill"},
		{"no test named", args("ability-check", "", "", 13, "Try"), "", "name a skill"},
		{"unknown skill", args("ability-check", "", "juggling", 13, "Juggle"), "", "unknown skill"},
		{"unknown kind", args("attack", "strength", "", 13, "Hit"), "", "kind must be"},
		{"DC too high", args("ability-check", "strength", "", 40, "Lift"), "", "1 to 30"},
		{"no reason", args("ability-check", "strength", "", 10, ""), "", "reason"},
		{"long reason", args("ability-check", "strength", "", 10, strings.Repeat("x", 201)), "", "at most 200"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := requestCheck(ctx, tc.args)
			if tc.fail != "" {
				if err == nil || !strings.Contains(err.Error(), tc.fail) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil || result.Data["ability"] != tc.ability || result.Data["actor_id"] != actor.String() {
				t.Fatalf("result = %+v, %v", result, err)
			}
		})
	}
	if _, err := requestCheck(context.Background(), args("ability-check", "strength", "", 10, "Lift")); err == nil {
		t.Fatal("a check needs a character")
	}
}

func TestStoryArguments(t *testing.T) {
	for _, tc := range []struct {
		tool string
		args map[string]any
		ok   bool
	}{
		{"create_npc", map[string]any{"name": "Oake", "properties": map[string]any{"trade": "gardener"}}, true},
		{"create_npc", map[string]any{"properties": map[string]any{"notes": []any{map[string]any{"SRD521_target": 1}}}}, false},
		{"update_npc", map[string]any{"disposition": 10}, true},
		{"update_npc", map[string]any{"alive": true}, false},
	} {
		if err := storyArguments(tc.tool, tc.args); (err == nil) != tc.ok {
			t.Errorf("%s %v = %v", tc.tool, tc.args, err)
		}
	}
}
