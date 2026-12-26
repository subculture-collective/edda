package srd521

import "testing"

func TestBefuddlementExactSpellContract(t *testing.T) {
	spell, ok := CohortSpellByID(BefuddlementSpell)
	area, areaOK := AreaSpellByID(BefuddlementSpell)
	if !ok || !areaOK || spell.Level != 8 || spell.Casting != CastingAction || spell.RangeFeet != 150 || spell.NoVerbal || !spell.Somatic || spell.MaterialText != "a key ring with no keys" || spell.Concentration != 0 || area.Ability != "intelligence" || area.Shape != "creature" || !area.Fixed || !area.HalfOnSave || len(area.Damage) != 1 || area.Damage[0] != (DamageDice{"psychic", 10, 12}) || area.SaveDamage(120, false) != 120 || area.SaveDamage(120, true) != 60 {
		t.Fatalf("source spell %+v area %+v", spell, area)
	}
}

// A befuddled creature repeats the save at the end of every 30 days. One that can't
// meet the DC rolls nothing and stays befuddled.
func TestBefuddledSeconds(t *testing.T) {
	const month = 30 * 86400
	for _, tc := range []struct {
		name  string
		save  AreaSave
		faces []int
		want  int
	}{
		{"the first save", AreaSave{DC: 15, Modifier: 2}, []int{12}, month},
		{"the third save", AreaSave{DC: 15, Modifier: 2}, []int{0, 11, 19}, 3 * month},
		{"Magic Resistance", AreaSave{DC: 15, Modifier: 2, Advantage: true}, []int{0, 12}, month},
		{"never", AreaSave{DC: 18, Modifier: -3}, nil, 0},
	} {
		dice := &attackDice{values: tc.faces}
		if got, err := BefuddledSeconds(tc.save, dice); err != nil || got != tc.want {
			t.Errorf("%s: %d %v, want %d", tc.name, got, err, tc.want)
		}
	}
	// Edda rolls ten years of saves and no more.
	if got, err := BefuddledSeconds(AreaSave{DC: 20}, cohortFace(1)); err != nil || got != 0 {
		t.Errorf("a creature that always fails: %d %v", got, err)
	}
}
