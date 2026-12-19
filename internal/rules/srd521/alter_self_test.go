package srd521

import "testing"

type alterSelfDice struct {
	values []int
	calls  int
}

func (d *alterSelfDice) Intn(int) int {
	v := d.values[d.calls]
	d.calls++
	return v
}

func TestAlterSelfChoicesAndFormChanges(t *testing.T) {
	spell, ok := CohortSpellByID(AlterSelfSpell)
	if !ok || spell.Level != 2 || !spell.Somatic || spell.Concentration != 3600 || !spell.ChoiceRequired() {
		t.Fatalf("contract: %+v ok=%v", spell, ok)
	}
	for _, form := range []string{AlterSelfAppearance, AlterSelfAquatic, AlterSelfClaws, AlterSelfFangs, AlterSelfHorns, AlterSelfHooves} {
		if _, choice, ok := ParseCohortEntry(AlterSelfSpell + ":" + form); !ok || choice != form {
			t.Errorf("initial %q did not parse", form)
		}
		changed, ok := AlterSelfChange("change-" + form)
		if !ok || changed != form || !FollowUp("change-"+form) {
			t.Errorf("replacement %q: %q %v", form, changed, ok)
		}
	}
	for form, kind := range map[string]string{AlterSelfClaws: "slashing", AlterSelfFangs: "piercing", AlterSelfHorns: "piercing", AlterSelfHooves: "bludgeoning"} {
		if got := AlterSelfDamageType(form); got != kind {
			t.Errorf("%s damage %q, want %q", form, got, kind)
		}
	}
	if AlterSelfDamageType(AlterSelfAppearance) != "" || AlterSelfDamageType(AlterSelfAquatic) != "" {
		t.Error("non-weapon form gained a damage type")
	}
}

func TestResolveAlterSelfUnarmedUsesOnlyAttackAndD6(t *testing.T) {
	sheet := &CharacterSheet{RulesVersion: "srd-5.2.1", Proficiency: Value{Value: 3}, Spellcasting: &Spellcasting{Ability: "charisma", Modifier: Value{Value: 3}}}
	dice := &alterSelfDice{values: []int{14, 3}}
	r, err := ResolveAlterSelfUnarmed(sheet, 12, IncomingAttack{}, AlterSelfClaws, dice)
	if err != nil || r.Outcome != "hit" || r.Damage != 7 || r.DamageType != "slashing" || r.Modifier.Value != 6 || dice.calls != 2 {
		t.Fatalf("receipt=%+v calls=%d err=%v", r, dice.calls, err)
	}
}
