package srd521

import "testing"

func TestBookStudy(t *testing.T) {
	sheet := checkSheet(t)
	b := BookStudy{Accurate: true, Nonfiction: true, Subject: "occult", Topic: "occult", Skill: "arcana", DC: 15}
	roll, ok := b.Roll()
	if !ok {
		t.Fatal("missing consultation")
	}
	for _, with := range []bool{true, false} {
		check := roll
		want := 17
		if !with {
			check = Check{Kind: AbilityCheck, Ability: "intelligence", Skill: "arcana"}
			want = 12
		}
		result, err := ResolveCheck(sheet, check, Difficulty{Value: 15, PlayerKnown: true, OutcomeKnown: true}, &sequenceDice{values: []int{11}})
		if err != nil || result.PlayerReceipt().Total != want {
			t.Fatal(err, want)
		}
	}
	for _, skill := range []string{"history", "religion", "nature"} {
		other := b
		other.Skill = skill
		if _, ok := other.Roll(); !ok {
			t.Fatal(skill)
		}
	}
	for _, change := range []func(*BookStudy){
		func(b *BookStudy) { b.Accurate = false }, func(b *BookStudy) { b.Nonfiction = false }, func(b *BookStudy) { b.Topic = "law" }, func(b *BookStudy) { b.Skill = "perception" }, func(b *BookStudy) { b.Skill = "investigation" }, func(b *BookStudy) { b.DC = 0 },
	} {
		bad := b
		change(&bad)
		if _, ok := bad.Roll(); ok {
			t.Fatal(bad)
		}
	}
	roll.Skill = "history"
	if _, _, err := CheckModifier(sheet, roll); err == nil {
		t.Fatal("transferred to another skill")
	}
}
