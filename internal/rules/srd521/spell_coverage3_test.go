package srd521

import (
	"slices"
	"testing"
)

func TestCoverage3SpellsMatchTheirSourceRecords(t *testing.T) {
	pinned := coveragePinned(t)
	for _, s := range coverage3Spells {
		r, ok := pinned[s.ID]
		if !ok {
			t.Fatalf("%s has no pinned record", s.ID)
		}
		casting := map[string]string{"action": CastingAction, "bonus-action": CastingBonusAction}[r.CastingTime]
		cost := r.Components.Material != nil && r.Components.Material.CostCP != nil && *r.Components.Material.CostCP > 0
		if s.Label != r.Name || s.Level != r.Level || s.Casting != casting || s.Ritual != *r.Ritual || (s.Concentration > 0) != *r.Concentration || s.Somatic != *r.Components.Somatic || s.NoVerbal == *r.Components.Verbal || (s.MaterialText != "") != (r.Components.Material != nil) || s.Costly != cost {
			t.Errorf("%s: %+v does not match its record", s.ID, s)
		}
		if r.Range.Kind == "feet" && s.RangeFeet != r.Range.Feet || r.Range.Kind == "touch" && s.RangeFeet != 5 || r.Range.Kind == "self" && s.RangeFeet != 0 {
			t.Errorf("%s: range %d for %+v", s.ID, s.RangeFeet, r.Range)
		}
		if got, ok := CohortSpellByID(s.ID); !ok || got.ID != s.ID || !IsCoverage3Spell(s.ID) {
			t.Errorf("%s is not a cohort spell", s.ID)
		}
	}
}

func TestMirrorImageHitGoesToADuplicateOnAnyFaceOfThreeOrMore(t *testing.T) {
	for _, c := range []struct {
		name     string
		images   int
		faces    []int
		redirect bool
		after    int
	}{
		{"three images, 1 3 and 6: one is hit", 3, []int{1, 3, 6}, true, 2},
		{"three images, all low: the real creature is hit", 3, []int{1, 2, 2}, false, 3},
		{"a 2 is not a redirect", 1, []int{2}, false, 1},
		{"a 3 is", 1, []int{3}, true, 0},
		{"two images, one high", 2, []int{2, 5}, true, 1},
	} {
		got, err := ResolveMirrorImage(c.images, &waveDice{faces: c.faces})
		if err != nil || got.Redirected != c.redirect || got.After != c.after || got.Remaining != c.images || !slices.Equal(got.Dice, c.faces) {
			t.Errorf("%s: %+v %v", c.name, got, err)
		}
	}
	// A hit with no duplicate left rolls nothing, and a fourth is never made.
	for _, images := range []int{0, 4} {
		if got, err := ResolveMirrorImage(images, &waveDice{faces: []int{6, 6, 6, 6}}); err == nil {
			t.Errorf("%d images: %+v", images, got)
		}
	}
	if b := MirrorImageBypass(3, "x"); b.Redirected || b.After != 3 || len(b.Dice) != 0 {
		t.Errorf("bypass: %+v", b)
	}
}

func TestFireShieldChoosesOneResistanceAndTheOtherEruption(t *testing.T) {
	for choice, want := range map[string][2]string{FireShieldWarm: {"cold", "fire"}, FireShieldChill: {"fire", "cold"}} {
		resisted := FireShieldResistances("cast", choice)
		if len(resisted) != 1 || resisted[0].DamageType != want[0] || resisted[0].Validate() != nil {
			t.Errorf("%s resists %+v", choice, resisted)
		}
		got, err := RollFireShield(choice, &waveDice{faces: []int{3, 7}})
		if err != nil || got.DamageType != want[1] || got.Damage != 10 || len(got.Dice) != 2 {
			t.Errorf("%s erupts %+v %v", choice, got, err)
		}
	}
	// Neither a missing choice nor a third one is a shield.
	for _, choice := range []string{"", "both", "fire"} {
		if len(FireShieldResistances("cast", choice)) != 0 {
			t.Errorf("%q resists", choice)
		}
		if _, err := RollFireShield(choice, &waveDice{faces: []int{1, 1}}); err == nil {
			t.Errorf("%q erupts", choice)
		}
	}
	spell, _ := CohortSpellByID(FireShieldSpell)
	if !spell.ChoiceRequired() || len(spell.Choices()) != 2 {
		t.Errorf("choices: %+v", spell.Choices())
	}
}
