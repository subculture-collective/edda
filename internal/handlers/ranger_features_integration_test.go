//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// newRangerTable is an isolated Ranger of level facing the spatial fixture's
// foe at 5 feet, with no weapon held.
func newRangerTable(t *testing.T, level int) *featureTable {
	t.Helper()
	f := newResourceTable(t, "ranger", level, 10)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.openFoe()
	return f
}

// Extra Attack gives the Ranger two attacks with the Attack action on its own
// turn from level 5, and never a third.
func TestIntegrationRangerAttackActionCounts(t *testing.T) {
	for _, want := range []struct{ level, attacks int }{{4, 1}, {5, 2}, {20, 2}} {
		f := newRangerTable(t, want.level)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		if got := f.encounter().Actors[0].AttacksPerAction; got != want.attacks {
			t.Fatalf("level %d: %d attacks", want.level, got)
		}
		strike := game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage}
		for i := 0; i < want.attacks; i++ {
			p := f.previewIntent(strike)
			resource := "attack-action"
			if i > 0 {
				resource = "extra-attack"
			}
			if !p.Available || p.Costs[0].ResourceID != resource {
				t.Fatalf("level %d attack %d: %+v", want.level, i+1, p)
			}
			if i == 0 && want.attacks > 1 && !strings.Contains(strings.Join(p.Options, " "), "makes ") {
				t.Fatalf("level %d: no count in %v", want.level, p.Options)
			}
			f.roll(f.request(p, f.target), 15)
		}
		f.refused(strike, "no eligible action")
	}
}

// Roving adds 10 feet to the Ranger's turn movement from level 6.
func TestIntegrationRangerRovingMovement(t *testing.T) {
	for _, want := range []struct{ level, movement int }{{5, 30}, {6, 40}, {20, 40}} {
		f := newRangerTable(t, want.level)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		if got := f.encounter().Budget.Movement; got != want.movement {
			t.Fatalf("level %d: %d feet of movement, want %d", want.level, got, want.movement)
		}
	}
}
