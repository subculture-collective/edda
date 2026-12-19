package srd521

import "testing"

func TestQuasitRendDoesNotAcquireAnInventedSaveOrOtherAction(t *testing.T) {
	m, v, err := FoeRecord(FoeQuasit)
	if err != nil || !quasitShape(m) || !MagicResistant(m) {
		t.Fatalf("record %v", err)
	}
	q := FoeStatBlock{Slug: FoeQuasit, Version: v}
	for _, attack := range []string{"scare", "invisibility", "shape-shift"} {
		if _, _, err := q.FoeAttack(attack); err == nil {
			t.Fatalf("unexpected attack %s", attack)
		}
	}
	m.Actions[0].Save = &MonsterSave{Ability: "con", DC: 10}
	if quasitShape(m) {
		t.Fatal("invented Rend save accepted")
	}
}
