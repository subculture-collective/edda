package handlers

import (
	"encoding/json"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// The real Counterspell, Acid Arrow and delayed damage payloads reach clients
// as events, in resolution order.
func TestSpellRuleReceiptsBecomeResolutionEvents(t *testing.T) {
	call := func(tool string, payload map[string]any) engine.AppliedToolCall {
		raw, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		return engine.AppliedToolCall{Tool: tool, Result: raw}
	}
	delayed := []srd521.DelayedDamage{
		{CastID: "a", Spell: srd521.AcidArrowSpell, Status: srd521.DelayedResolved, Reason: "tick"},
		{CastID: "b", Spell: srd521.AcidArrowSpell, Status: srd521.DelayedPending},
	}
	attack := &srd521.AttackReceipt{RulesVersion: "srd-5.2.1", Weapon: "Unarmed Strike", Outcome: "miss"}
	for name, tc := range map[string]struct {
		call engine.AppliedToolCall
		want []string
	}{
		"counterspell":   {call("srd_counterspell", map[string]any{"receipt": &srd521.CounterspellReceipt{RulesVersion: "srd-5.2.1", Status: srd521.CounterspellCountered}}), []string{"srd_counterspell"}},
		"unknown status": {call("srd_counterspell", map[string]any{"receipt": &srd521.CounterspellReceipt{RulesVersion: "srd-5.2.1", Status: "other"}}), nil},
		"acid arrow that ends the encounter": {call("srd_acid_arrow", map[string]any{
			"receipt":        &srd521.AcidArrowReceipt{RulesVersion: "srd-5.2.1", Spell: srd521.AcidArrowSpell},
			"delayed_damage": []srd521.DelayedDamage{{Spell: srd521.AcidArrowSpell, Status: srd521.DelayedUnavailable, Reason: "closed"}},
		}), []string{"srd_acid_arrow", "srd_delayed_damage"}},
		"tick after the creature's attack": {call("srd_encounter", map[string]any{"npc_receipts": []*srd521.AttackReceipt{attack}, "delayed_damage": delayed}), []string{"srd_attack", "srd_delayed_damage"}},
	} {
		var got []string
		for _, event := range engineResolutionEventsToAPI([]engine.AppliedToolCall{tc.call}) {
			got = append(got, event.Type)
		}
		if !slices.Equal(got, tc.want) {
			t.Fatalf("%s: events %v, want %v", name, got, tc.want)
		}
	}
}
