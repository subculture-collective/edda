//go:build integration

package handlers_test

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestIntegrationEyebiteAwakening(t *testing.T) {
	for _, end := range []string{"shake", "damage", "end"} {
		t.Run(end, func(t *testing.T) {
			f := newCoverage7Table(t, srd521.EyebiteSpell, "magic-missile")
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			req := f.request(f.cast("eyebite:asleep", 6), f.target)
			f.roll(req, 3)
			if !f.foe().IsUnconscious() || !f.foe().IsProne() || f.slotSpent(6) != 1 {
				t.Fatal("failed Wisdom save did not cause sleep")
			}
			f.endTurnAnyway()
			if !f.foe().IsUnconscious() {
				t.Fatal("woke without damage, shake or ending")
			}
			switch end {
			case "shake":
				p := f.cast("eyebite:shake", 0)
				if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "action", Amount: 1}}) {
					t.Fatalf("shake preview: %+v", p)
				}
				shake := f.request(p, f.target)
				f.rollsBack(shake, nil, actionStages...)
				shake, result := f.races(shake)
				f.replays(shake, result)
				if f.cast("eyebite:shake", 0).Available || f.encounter().Budget.Action {
					t.Fatal("free or repeat shake")
				}
			case "damage":
				missiles := f.request(f.cast("magic-missile", 1), uuid.Nil)
				missiles.TargetIDs = []uuid.UUID{f.target}
				f.roll(missiles, 1, 1, 1)
			case "end":
				f.act(srd521.EndConcentration, "", uuid.Nil)
				if f.concentrationOf() != nil || f.savedBuild().Casting.SpellCohort.Eyebite != nil {
					t.Fatal("dismissal retained Eyebite")
				}
			}
			if f.foe().IsUnconscious() || len(f.encounter().Afflictions) != 0 || f.slotSpent(6) != 1 {
				t.Fatalf("sleep still present: %+v", f.foe().Instances)
			}
			if end != "end" && (f.concentrationOf() == nil || f.concentrationOf().ID != req.ActionID.String()) {
				t.Fatal("ending one effect dropped concentration")
			}
		})
	}
}
