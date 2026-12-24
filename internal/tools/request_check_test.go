package tools

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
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
			result, err := requestCheck(ctx, tc.args, nil)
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
	if _, err := requestCheck(context.Background(), args("ability-check", "strength", "", 10, "Lift"), nil); err == nil {
		t.Fatal("a check needs a character")
	}
}

// judge is a rules engine that refuses one item.
type judge struct {
	check srd521.Check
	said  srd521.Circumstances
}

func (j *judge) JudgeCheck(_ context.Context, _, _ uuid.UUID, check srd521.Check, said srd521.Circumstances) error {
	j.check, j.said = check, said
	if said.Gear == "Crowbar" {
		return errors.New("the character has nothing called that")
	}
	return nil
}

func TestRequestCheckCircumstances(t *testing.T) {
	ctx := WithCurrentCampaignID(WithCurrentPlayerCharacterID(context.Background(), uuid.New()), uuid.New())
	climb := func(more map[string]any) map[string]any {
		args := map[string]any{"kind": "ability-check", "skill": "athletics", "dc": 15, "reason": "Climb"}
		maps.Copy(args, more)
		return args
	}
	j := &judge{}
	result, err := requestCheck(ctx, climb(map[string]any{"involves": []any{"climbing", "climbing", "sight"}, "gear": " Rope ", "advantage": "a friend's help", "disadvantage": "", "against": nil}), j)
	if err != nil {
		t.Fatal(err)
	}
	want := srd521.Circumstances{Involves: []string{"climbing", "sight"}, Gear: "Rope", Advantage: "a friend's help"}
	if !reflect.DeepEqual(j.said, want) || j.check.Skill != "athletics" || j.check.Ability != "strength" || j.check.Kind != "ability-check" {
		t.Fatalf("judged %+v, %+v", j.check, j.said)
	}
	raw, err := json.Marshal(result.Data)
	var recorded srd521.Circumstances
	if err != nil || json.Unmarshal(raw, &recorded) != nil || !reflect.DeepEqual(recorded, want) || strings.Contains(string(raw), "against") {
		t.Fatalf("recorded %s, %v", raw, err)
	}
	for name, tc := range map[string]struct {
		more  map[string]any
		judge CheckJudge
		fail  string
	}{
		"refused by the rules":    {map[string]any{"gear": "Crowbar"}, j, "nothing called"},
		"an unknown circumstance": {map[string]any{"involves": []any{"singing"}}, j, "involves can't be"},
		"no list":                 {map[string]any{"involves": "climbing"}, j, "must be a list"},
		"no names":                {map[string]any{"involves": []any{3}}, j, "list of names"},
		"a condition for a check": {map[string]any{"against": "charmed"}, j, "for a saving throw"},
		"no rules engine":         {map[string]any{"advantage": "luck"}, nil, "leave them out"},
	} {
		if _, err := requestCheck(ctx, climb(tc.more), tc.judge); err == nil || !strings.Contains(err.Error(), tc.fail) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := requestCheck(ctx, climb(nil), nil); err != nil {
		t.Errorf("a plain check needs no judge: %v", err)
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
