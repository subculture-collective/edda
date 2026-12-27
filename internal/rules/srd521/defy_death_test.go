package srd521

import "testing"

func TestDefyDeathKeptNaturalFaceAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		name          string
		faces         []int
		disadvantage  []string
		bonus         int
		face, hp      int
		mode, outcome string
	}{
		{"advantage", []int{1, 17}, nil, 0, 18, 1, "advantage", "regain-1-hp"},
		{"nineteen", []int{18, 1}, nil, 0, 19, 1, "advantage", "regain-1-hp"},
		{"twenty", []int{19, 1}, nil, 0, 20, 1, "advantage", "regain-1-hp"},
		{"not total", []int{15, 16}, nil, 3, 17, 0, "advantage", "success"},
		{"natural one", []int{0, 0}, nil, 20, 1, 0, "advantage", "two-failures"},
		{"cancelled", []int{17}, []string{"typed test disadvantage"}, 0, 18, 1, "ordinary", "regain-1-hp"},
		{"cancelled below threshold", []int{16}, []string{"typed test disadvantage"}, 3, 17, 0, "ordinary", "success"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := &attackDice{values: tc.faces}
			r, err := resolveDeathSave(DeathSaves{}, 148, "", "", d, true, false, false, false, Wards{}, "", tc.disadvantage, Term{Value: tc.bonus, SourceID: "test"})
			if err != nil || d.calls != len(tc.faces) || r.Die != tc.face || r.HPAfter != tc.hp || r.DeathSaveMode != tc.mode || r.Outcome != tc.outcome {
				t.Fatalf("roll: %+v %v", r, err)
			}
		})
	}
}
