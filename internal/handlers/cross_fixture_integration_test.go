//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A declared saving throw is a D20 Test, so untrained Heavy armor gives it
// Disadvantage with Strength or Dexterity, as it does the other tests.
func TestIntegrationUntrainedArmorGivesDeclaredSaveDisadvantage(t *testing.T) {
	c := newClassTable(t, "barbarian5_fast_movement.json", 5, 50, 6500, func(b map[string]any) { b["armor"] = "chain-mail" })
	declare := func(ability string) {
		c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_save_damage}',$2::jsonb) WHERE id=$1`, c.actor, saveEffect("s1", ability, 14, true))
	}
	intent := game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"}
	const note = "Disadvantage on this roll (no training with Chain Mail): roll two d20s and keep the lower."
	for _, ability := range []string{"dexterity", "strength"} {
		declare(ability)
		before := campaignSnapshot(t, c.campaign)
		if preview := c.prepare(intent); !preview.Available || !slices.Contains(preview.Options, note) {
			t.Fatalf("%s: %+v", ability, preview)
		}
		if campaignSnapshot(t, c.campaign) != before {
			t.Fatalf("%s: the preview changed state", ability)
		}
		if result := c.confirm(c.request(intent, uuid.Nil), 3, 4, 18, 9); !strings.Contains(result.Narrative, "(disadvantage, d20 19 and 10)") {
			t.Fatalf("%s: %s", ability, result.Narrative)
		}
	}
	// A Wisdom save is not affected: the two damage dice, then one d20.
	declare("wisdom")
	result := c.confirm(c.request(intent, uuid.Nil), 3, 4, 9)
	if !strings.Contains(result.Narrative, "Wisdom saving throw") {
		t.Fatalf("Wisdom save: %s", result.Narrative)
	}

	// Without the armor the Dexterity save is open, and the Fast Movement
	// fixture has no Danger Sense: one d20.
	u := newClassTable(t, "barbarian5_fast_movement.json", 5, 50, 6500, nil)
	u.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_save_damage}',$2::jsonb) WHERE id=$1`, u.actor, saveEffect("s1", "dexterity", 14, true))
	preview := u.prepare(intent)
	if !preview.Available || strings.Contains(strings.Join(preview.Options, " "), "Danger Sense") {
		t.Fatalf("unarmored: %+v", preview)
	}
	if result := u.confirm(u.request(intent, uuid.Nil), 3, 4, 9); strings.Contains(result.Narrative, "Advantage") {
		t.Fatalf("unarmored Dexterity save: %s", result.Narrative)
	}
}
