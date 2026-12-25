package srd521

import (
	"slices"
	"testing"
)

func TestGustOfWindContract(t *testing.T) {
	spell, ok := CohortSpellByID(GustOfWindSpell)
	area, isArea := spell.Area()
	if !ok || !isArea || spell.Level != 2 || spell.Casting != CastingAction || spell.Concentration != 60 || spell.RangeFeet != 0 || !spell.Somatic || spell.Ritual {
		t.Fatalf("contract: %+v", spell)
	}
	if area.Shape != "line" || area.SizeFeet != 60 || !area.FromCaster || area.Ability != "strength" {
		t.Fatalf("area: %+v", area)
	}
	rule, _ := ZoneRuleFor(GustOfWindSpell)
	if !slices.Equal(rule.Triggers, []string{ZoneTurnEnd}) || !rule.Headwind {
		t.Fatalf("zone: %+v", rule)
	}
	turn := func(c SpellChoice) bool { return c.ID == GustTurn }
	if i := slices.IndexFunc(spell.Choices(), turn); i < 0 || !spell.Choices()[i].Slotless || spell.ChoiceRequired() || !FollowUp(GustTurn) || spell.CastingFor(GustTurn) != CastingBonusAction || spell.CastingFor("") != CastingAction {
		t.Fatalf("turning: %+v", spell.Choices())
	}
	for _, list := range []string{"druid", "ranger", "sorcerer", "wizard"} {
		if !SpellOnClassList(list, GustOfWindSpell) {
			t.Errorf("not on the %s list", list)
		}
	}
	if slices.ContainsFunc(cohortSpellContracts(), func(s CohortSpell) bool {
		return s.ID != GustOfWindSpell && slices.ContainsFunc(s.Choices(), turn)
	}) {
		t.Error("another spell turns the wind")
	}
}

// Half of the protected flames go out: a d100 of 50 or less.
func TestGustOfWindBlowsOutProtectedFlames(t *testing.T) {
	rolls, out, err := BlowOut(4, &waveDice{faces: []int{1, 50, 51, 100}})
	if err != nil || out != 2 || !slices.Equal(rolls, []int{1, 50, 51, 100}) {
		t.Fatalf("%v, %d out: %v", rolls, out, err)
	}
	if rolls, out, err = BlowOut(0, nil); err != nil || out != 0 || len(rolls) != 0 {
		t.Fatalf("no flames: %v, %d, %v", rolls, out, err)
	}
}
