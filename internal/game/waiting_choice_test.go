package game

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestWaitingChoiceAnswer(t *testing.T) {
	w := &WaitingChoice{Text: "What now?", Dice: 3, Most: 2}
	for _, entry := range []string{"empowered-spell:1", "empowered-spell:2", "empowered-spell:3", srd521.EmpoweredAccept} {
		w.add(combat.EncounterRollChoice, entry, "Label of "+entry)
	}
	for _, tc := range []struct {
		numbers []int
		want    string
	}{
		{[]int{2}, "empowered-spell:2"},
		{[]int{4}, srd521.EmpoweredAccept},
		{[]int{3, 1}, "empowered-spell:1,3"},
		{[]int{2, 2}, "empowered-spell:2"},
		{[]int{1, 2, 3}, ""}, // more than Most
		{[]int{1, 4}, ""},    // the last answer is no die
		{[]int{5}, ""},
		{[]int{0}, ""},
		{nil, ""},
	} {
		if answer, ok := w.Answer(tc.numbers); ok != (tc.want != "") || answer.EntryID != tc.want {
			t.Errorf("%v: %q %t, want %q", tc.numbers, answer.EntryID, ok, tc.want)
		}
	}
	if text := w.String(); text != "What now?\n1. Label of empowered-spell:1\n2. Label of empowered-spell:2\n3. Label of empowered-spell:3\n4. Label of empowered-accept" {
		t.Errorf("list: %s", text)
	}
}
