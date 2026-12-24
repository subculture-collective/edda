package tools

import (
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestParseWardSpring(t *testing.T) {
	wolf := uuid.New()
	creatures := []any{map[string]any{"npc_id": wolf.String(), "stat_block": " Wolf "}}
	held := []WardedCreature{{NPCID: wolf, StatBlock: "Wolf"}}
	for name, tc := range map[string]struct {
		args map[string]any
		want WardSpring
	}{
		"a creature":    {map[string]any{"spell": "Symbol", "which": " the vault ", "creatures": creatures}, WardSpring{Spell: "Symbol", Which: "the vault", Creatures: held}},
		"the character": {map[string]any{"spell": "Symbol", "creatures": []any{}, "character": true}, WardSpring{Spell: "Symbol", Character: true}},
		"a swimmer":     {map[string]any{"spell": "Control Water", "effect": srd521.WhirlpoolSwim, "creatures": creatures}, WardSpring{Spell: "Control Water", Effect: srd521.WhirlpoolSwim, Creatures: held}},
		"vehicles":      {map[string]any{"spell": "Control Water", "creatures": []any{}, "vehicles": float64(3)}, WardSpring{Spell: "Control Water", Vehicles: 3}},
	} {
		tc.args["reason"], tc.want.Reason = "It walks in.", "It walks in."
		if got, err := parseWardSpring(tc.args); err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
	for want, more := range map[string]map[string]any{
		"effect must be one of":     {"effect": "the cellar", "creatures": creatures},
		"vehicles must be a number": {"vehicles": float64(11)},
		"say in creatures":          {"creatures": []any{}},
		"names the same creature":   {"creatures": append(creatures, creatures...)},
		"character must be":         {"character": "yes"},
	} {
		args := map[string]any{"spell": "Symbol", "reason": "x"}
		for k, v := range more {
			args[k] = v
		}
		if _, err := parseWardSpring(args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q: %v", want, err)
		}
	}
}
