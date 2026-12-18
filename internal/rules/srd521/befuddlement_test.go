package srd521

import "testing"

func TestBefuddlementExactSpellContract(t *testing.T) {
	spell, ok := CohortSpellByID(BefuddlementSpell)
	area, areaOK := AreaSpellByID(BefuddlementSpell)
	if !ok || !areaOK || spell.Level != 8 || spell.Casting != CastingAction || spell.RangeFeet != 150 || spell.NoVerbal || !spell.Somatic || spell.MaterialText != "a key ring with no keys" || spell.Concentration != 0 || area.Ability != "intelligence" || area.Shape != "creature" || !area.Fixed || !area.HalfOnSave || len(area.Damage) != 1 || area.Damage[0] != (DamageDice{"psychic", 10, 12}) || area.SaveDamage(120, false) != 120 || area.SaveDamage(120, true) != 60 {
		t.Fatalf("source spell %+v area %+v", spell, area)
	}
}
