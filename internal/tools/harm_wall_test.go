package tools

import (
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestParseWallHarm(t *testing.T) {
	wolf := uuid.New()
	base := func(more map[string]any) map[string]any {
		args := map[string]any{"spell": "Wall of Ice", "reason": "The ogre swings its club."}
		for k, v := range more {
			args[k] = v
		}
		return args
	}
	plan := func(set func(*WallHarm)) WallHarm {
		p := WallHarm{Spell: "Wall of Ice", Reason: "The ogre swings its club."}
		set(&p)
		return p
	}
	creatures := []any{map[string]any{"npc_id": wolf.String()}}
	for name, tc := range map[string]struct {
		args map[string]any
		want WallHarm
	}{
		"damage":    {base(map[string]any{"damage": 12, "damage_type": "bludgeoning", "which": " the pass "}), plan(func(p *WallHarm) { p.Damage, p.DamageType, p.Which = 12, "bludgeoning", "the pass" })},
		"collapses": {base(map[string]any{"collapses": true}), plan(func(p *WallHarm) { p.Collapses = true })},
		"creatures": {base(map[string]any{"creatures": creatures, "teleports": true}), plan(func(p *WallHarm) { p.Creatures, p.Teleports = []WardedCreature{{NPCID: wolf}}, true })},
		"means":     {base(map[string]any{"means": "daylight"}), plan(func(p *WallHarm) { p.Means = "daylight" })},
		"near":      {base(map[string]any{"creatures": creatures, "near": true}), plan(func(p *WallHarm) { p.Creatures, p.Near = []WardedCreature{{NPCID: wolf}}, true })},
		"character": {base(map[string]any{"character": true}), plan(func(p *WallHarm) { p.Character = true })},
	} {
		if got, err := parseWallHarm(tc.args); err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	for want, args := range map[string]map[string]any{
		"spell":                      {"reason": "x"},
		"reason":                     {"spell": "Wall of Ice"},
		"damage must be from 1":      base(map[string]any{"damage": 0, "damage_type": "fire"}),
		"damage_type must be one of": base(map[string]any{"damage": 5}),
		"means must be one of":       base(map[string]any{"means": "a stern look"}),
		"near needs the creatures":   base(map[string]any{"character": true, "near": true}),
		"they don't go through":      base(map[string]any{"creatures": creatures, "near": true, "teleports": true}),
		"say one thing":              base(nil),
		"one thing about":            base(map[string]any{"damage": 5, "damage_type": "fire", "character": true}),
	} {
		if _, err := parseWallHarm(args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q: %v", want, err)
		}
	}
}
