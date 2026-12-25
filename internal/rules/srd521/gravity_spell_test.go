package srd521

import (
	"slices"
	"strings"
	"testing"
)

func TestReverseGravity(t *testing.T) {
	spell := circle(t, ReverseGravitySpell)
	area, ok := spell.Area()
	if !ok || spell.Level != 7 || spell.Casting != CastingAction || spell.Concentration != 60 || spell.RangeFeet != 100 || !spell.Somatic || spell.MaterialText == "" {
		t.Fatalf("%+v", spell)
	}
	if area.Shape != "cylinder" || area.SizeFeet != 50 || ReverseGravityHeight != 100 || area.Ability != "dexterity" || area.Effect != EffectReverse || len(area.Damage) != 0 {
		t.Fatalf("%+v", area)
	}
	// Whoever comes in may grab something. Standing there asks for nothing more.
	rule, ok := ZoneRuleFor(ReverseGravitySpell)
	if !ok || !slices.Equal(rule.Triggers, []string{ZoneEnters}) || rule.Difficult || rule.Obscurement != "" {
		t.Fatalf("%+v", rule)
	}
	if !StaysPut(ReverseGravitySpell) || !StaysPut(DelayedBlastSpell) || StaysPut(WebSpell) || StaysPut(FogCloudSpell) {
		t.Error("the wrong areas stay where they were cast")
	}
	// The dice of the fall, up or down.
	for feet, dice := range map[int]int{5: 0, 10: 1, 35: 3, 100: 10} {
		if got := FallDice(feet); got != dice {
			t.Errorf("a fall of %d feet rolls %dd6", feet, got)
		}
	}
	// It has no damage of its own, no saving throw that hurts and no longer reach.
	for _, area := range metamagicAreaSpells {
		if area == ReverseGravitySpell {
			t.Error("Metamagic changes its area")
		}
	}
	if HeightenedAreaSpell(ReverseGravitySpell) {
		t.Error("Heightened Spell applies")
	}
	if got := (&Concentration{Spell: ReverseGravitySpell}).ExpiryNote(); !strings.Contains(got, "fell back down") {
		t.Error(got)
	}
}
