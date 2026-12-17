package game

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestArcaneOrbMaterialBoundary(t *testing.T) {
	b := &srd521.Build{Class: "warlock", Features: &srd521.FeatureFixture{}, Casting: &srd521.CastingBuild{}}
	spell, _, _ := srd521.ParseCohortEntry("hex:strength")
	if !arcaneOrbCanSupply(b, spell, "strength") {
		t.Fatal("Hex Material should accept the class focus")
	}
	// Keep the same entitled spell identity to isolate each material guard.
	for _, need := range []struct {
		text string
		cost bool
	}{
		{text: "a priced but reusable pearl", cost: true},
		{text: "incense, consumed"},
		{},
	} {
		s := spell
		s.MaterialText, s.Costly = need.text, need.cost
		if arcaneOrbCanSupply(b, s, "strength") {
			t.Fatalf("Orb admitted unsupported component: %+v", need)
		}
	}
}
