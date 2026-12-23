package srd521

import (
	"slices"
	"testing"
)

func TestLightIsAClassCantrip(t *testing.T) {
	for class, want := range map[string]bool{"bard": true, "cleric": true, "sorcerer": true, "wizard": true, "druid": false, "warlock": false} {
		cantrips, _ := startingSpells(class)
		if got := slices.ContainsFunc(cantrips, func(o CreationOption) bool { return o.ID == LightSpell }); got != want {
			t.Errorf("%s offers Light = %v, want %v", class, got, want)
		}
		b := &Build{Class: class, Features: &FeatureFixture{Spellbook: &WizardSpellbook{Cantrips: []string{LightSpell}}}, Casting: &CastingBuild{SpellCohort: &SpellCohortFixture{Spells: []string{LightSpell}}}}
		if got := LightSource(b, 1); want && got != prefix+class+"/spellcasting" {
			t.Errorf("%s Light source = %q", class, got)
		}
	}
	// A live Light may sit in a class caster's record; anything else may not.
	c := &CastingBuild{Verbal: true, Light: &LightEffect{ID: "cast", ItemID: "item", Color: "blue", ExpiresAt: LightDurationSeconds, BrightFeet: LightBrightFeet, DimFeet: LightDimFeet}}
	if otherCasting(c) != (CastingBuild{}) {
		t.Fatal("a live Light is refused")
	}
	c.Light.BrightFeet = 40
	if otherCasting(c) == (CastingBuild{}) {
		t.Fatal("an invalid Light is accepted")
	}
}
