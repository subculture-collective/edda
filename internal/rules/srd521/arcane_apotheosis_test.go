package srd521

import (
	"slices"
	"testing"
)

// Arcane Apotheosis: while Innate Sorcery is active, a level 20 Sorcerer uses
// one Metamagic option on each of its turns without spending Sorcery Points.
func TestArcaneApotheosisWaivesOneOption(t *testing.T) {
	plan := func(level int, active bool, waive string, own bool, options ...string) (*MetamagicPlan, error) {
		g := arcaneCaster(sorcerer(t, level, 16), FireBoltSpell, FireballSpell)
		g.build.Features.Metamagic = []string{"careful-spell", "distant-spell", "empowered-spell", "heightened-spell", "quickened-spell", "subtle-spell"}
		if active {
			until := 200
			g.build.Features.InnateSorceryUntil = &until
		}
		sheet := g.sheet()
		ApplyInnateSorcery(&g.build, sheet, 100)
		return PlanMetamagic(&g.build, sheet, options, MetamagicCast{Waive: waive, OwnUnspentTurn: own, Spell: circle(t, FireballSpell), PaidSlot: 3})
	}
	got, err := plan(20, true, "heightened-spell", true, "careful-spell", "heightened-spell")
	if err != nil {
		t.Fatal(err)
	}
	if got.Waived != "heightened-spell" || got.Total != 1 || got.PointsBefore != 20 || got.PointsAfter != 19 || !slices.Contains(got.SourceIDs, apotheosisSource) ||
		!slices.Equal(got.Charges, []MetamagicCharge{{Option: "careful-spell", Points: 1}, {Option: "heightened-spell", Points: 0}}) {
		t.Fatalf("waived: %+v", got)
	}
	// Without the waiver both options are paid.
	if got, err = plan(20, true, "", true, "careful-spell", "heightened-spell"); err != nil || got.Total != 3 || got.Waived != "" {
		t.Fatalf("paid: %+v %v", got, err)
	}
	for name, refused := range map[string]func() (*MetamagicPlan, error){
		"not on an unused own turn":  func() (*MetamagicPlan, error) { return plan(20, true, "subtle-spell", false, "subtle-spell") },
		"without Innate Sorcery":     func() (*MetamagicPlan, error) { return plan(20, false, "subtle-spell", true, "subtle-spell") },
		"below level 20":             func() (*MetamagicPlan, error) { return plan(19, true, "subtle-spell", true, "subtle-spell") },
		"an option not on the spell": func() (*MetamagicPlan, error) { return plan(20, true, "careful-spell", true, "subtle-spell") },
	} {
		if got, err := refused(); err == nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
