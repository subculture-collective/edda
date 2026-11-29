//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A declared saving throw is a D20 Test, so untrained Heavy armor must close
// its preview as it closes the other Strength and Dexterity tests. Offering it
// and then refusing the confirmation would strand the player.
func TestIntegrationUntrainedArmorClosesDeclaredSave(t *testing.T) {
	c := newClassTable(t, "barbarian5_fast_movement.json", 5, 50, 6500, func(b map[string]any) { b["armor"] = "chain-mail" })
	declare := func(ability string) {
		c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_save_damage}',$2::jsonb) WHERE id=$1`, c.actor, saveEffect("s1", ability, 14, true))
	}
	intent := game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"}
	for _, ability := range []string{"dexterity", "strength"} {
		declare(ability)
		before := campaignSnapshot(t, c.campaign)
		if preview := c.prepare(intent); preview.Available || !strings.Contains(preview.Reason, "without training") || preview.Modifier != nil {
			t.Fatalf("%s: %+v", ability, preview)
		}
		if campaignSnapshot(t, c.campaign) != before {
			t.Fatalf("%s: the preview changed state", ability)
		}
	}
	// A Wisdom save is not affected: one d20, then the two damage dice first.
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
