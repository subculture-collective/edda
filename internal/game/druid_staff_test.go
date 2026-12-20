package game

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"testing"
)

func TestDruidStaffOnlySuppliesOrdinaryOwnedClassMaterials(t *testing.T) {
	b := &srd521.Build{Class: "druid", Features: &srd521.FeatureFixture{Profile: srd521.FeatureFixtureProfile, Entitled: true, DruidUnarmored: true}, Casting: &srd521.CastingBuild{SpellCohort: &srd521.SpellCohortFixture{Profile: srd521.DruidCastProfile, Entitled: true}}}
	for _, tt := range []struct {
		id, choice string
		want       bool
	}{
		{srd521.GoodberrySpell, "", true},
		{srd521.CureWoundsSpell, "", false},
		{srd521.StoneskinSpell, "", false},
		{srd521.RevivifySpell, "", false},
		{srd521.HexSpell, "", false},
	} {
		s, ok := srd521.CohortSpellByID(tt.id)
		if !ok || druidStaffCanSupply(b, s, tt.choice) != tt.want {
			t.Errorf("focus qualification %s: lookup %v; want %v", tt.id, ok, tt.want)
		}
	}
	s, _ := srd521.CohortSpellByID(srd521.GoodberrySpell)
	b.Features.DruidUnarmored = false
	if druidStaffCanSupply(b, s, "") {
		t.Fatal("legacy fixture acquired new focus authority")
	}
}
