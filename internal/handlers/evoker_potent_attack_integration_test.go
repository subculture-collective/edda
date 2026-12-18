//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestIntegrationEvokerPotentMissDoesNotApplyRayRider(t *testing.T) {
	for _, tt := range []struct {
		name, subclass string
		face           int
		rolls          []int
		expected       int
		slow           bool
	}{
		{"Evoker miss", srd521.Evoker, 1, []int{1, 1, 1, 2, 4}, 3, false},
		{"ordinary Wizard miss", "", 1, []int{1, 1}, 0, false},
		{"Evoker hit", srd521.Evoker, 14, []int{14, 14, 1, 2, 4}, 7, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newWizardCastTable(t)
			f.spend(map[string]any{"subclass": tt.subclass, "spellbook": map[string]any{"cantrips": []string{"acid-splash", "ray-of-frost", "dancing-lights", "fire-bolt", "light"}, "book": []string{"magic-missile", "shield", "sleep"}, "prepared": []string{"magic-missile", "shield"}}})
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			hp := f.foeHP()
			p := f.cast(srd521.RayOfFrostSpell, 0)
			if advertised := strings.Contains(strings.Join(p.Options, " "), "Potent Cantrip"); advertised != (tt.subclass != "") {
				t.Fatalf("preview: %+v", p)
			}
			req := f.request(p, f.target)
			var result *engine.TurnResult
			if tt.name == "Evoker miss" {
				f.rollsBack(req, tt.rolls, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
				req, result = f.races(req, tt.rolls...)
			} else {
				result = f.roll(req, tt.rolls...)
			}
			got := receiptAs[srd521.CohortCastReceipt](t, result)
			if f.foeHP() != hp-tt.expected || got.Total != tt.expected || strings.Contains(got.Results[0].Outcome, "Speed is reduced") != tt.slow || (f.foe().SlowedFeet == 10) != tt.slow || slices.Contains(got.SourceIDs, srd521.EvokerPotentAttackSource) != (tt.name == "Evoker miss") {
				t.Fatalf("wrong attack: %+v hp=%d want=%d", got, f.foeHP(), hp-tt.expected)
			}
			f.roll(req)
			if f.foeHP() != hp-tt.expected {
				t.Fatal("replay dealt damage again")
			}
		})
	}
}
