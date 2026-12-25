package srd521

import (
	"slices"
	"testing"
)

func TestEarthquake(t *testing.T) {
	spell := circle(t, EarthquakeSpell)
	area, ok := spell.Area()
	if !ok || spell.Level != 8 || spell.Casting != CastingAction || spell.Concentration != 60 || spell.RangeFeet != 500 || !spell.Somatic || spell.MaterialText != "a fractured rock" {
		t.Fatalf("%+v", spell)
	}
	if area.Shape != "circle" || area.SizeFeet != 100 || area.Ability != "dexterity" || area.Effect != EffectQuake || len(area.Damage) != 0 || area.FromCaster {
		t.Fatalf("%+v", area)
	}
	// Nobody saves because its own turn starts or ends there.
	rule, ok := ZoneRuleFor(EarthquakeSpell)
	if !ok || !rule.Difficult || len(rule.Triggers) != 0 || rule.Obscurement != "" {
		t.Fatalf("%+v", rule)
	}
	if !StaysPut(EarthquakeSpell) || slices.Contains(metamagicAreaSpells, EarthquakeSpell) || HeightenedAreaSpell(EarthquakeSpell) {
		t.Error("its area stays in its place, and no Metamagic changes it")
	}
}

func TestFissures(t *testing.T) {
	if n, err := RollFissures(&waveDice{faces: []int{2}}); err != nil || n != 2 {
		t.Errorf("a d6 that shows 2 opens %d fissures: %v", n, err)
	}
	for face, feet := range map[int]int{1: 10, 7: 70, 10: 100} {
		if got, err := RollFissureDepth(&waveDice{faces: []int{face}}); err != nil || got != feet {
			t.Errorf("a d10 that shows %d makes it %d feet deep: %v", face, got, err)
		}
	}
}

func TestCollapsingStructures(t *testing.T) {
	// A building 40 feet high hits whoever is within 20 feet of it.
	for height, feet := range map[int]int{40: 20, 15: 7, 1: 0} {
		if got := RubbleReach(height); got != feet {
			t.Errorf("one %d feet high reaches %d feet", height, got)
		}
	}
	for hp, tremors := range map[int]int{1: 1, 50: 1, 51: 2, 200: 4} {
		if got := QuakeTremors(hp); got != tremors {
			t.Errorf("%d Hit Points last %d tremors", hp, got)
		}
	}
	held := Rubble("a-cast")
	if held.Condition != ConditionRestrained || held.EscapeDC != 0 || MagicalSource(held.Source) || !EscapableSpellSource(held.Source) || held.ID != "rubble:a-cast" || RubbleDC != 20 {
		t.Errorf("%+v", held)
	}
	if after, err := (Conditions{}).WithInstance(held); err != nil || !after.Has(ConditionRestrained) {
		t.Errorf("%+v: %v", after, err)
	}
}

func TestATremorBreaksConcentration(t *testing.T) {
	b, sheet := concentratingCleric(t, 10)
	got, err := ResolveConcentrationEvents(b, sheet, []ConcentrationEvent{{Kind: ConcentrationEarthquake}}, 28806, &waveDice{})
	if err != nil || len(got) != 1 || b.Casting.Concentration != nil || got[0].Reason != "Concentration ended: failed the Earthquake save." || !slices.Contains(got[0].SourceIDs, SourceID(EarthquakeSpell)) {
		t.Fatalf("%+v: %v", got, err)
	}
}
