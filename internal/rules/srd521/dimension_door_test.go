package srd521

import (
	"encoding/json"
	"testing"
)

func TestDimensionDoorExactSurvey(t *testing.T) {
	for _, tc := range []struct {
		v     DoorVector
		limit int
		want  bool
	}{
		{DoorVector{0, 0, -500}, 500, true},
		{DoorVector{0, 0, -501}, 500, false},
		{DoorVector{300, -400, 0}, 500, true},
		{DoorVector{300, -400, 1}, 500, false},
		{DoorVector{3, 4, 0}, 5, true},
		{DoorVector{3, 4, 1}, 5, false},
	} {
		if actual := tc.v.Within(tc.limit); actual != tc.want {
			t.Errorf("%v within %d: got %t", tc.v, tc.limit, actual)
		}
	}
	for _, input := range []string{`[]`, `[0,0]`, `[0,0,-200,0]`, `[0,null,-200]`, `[0,0,-200.5]`, `null`} {
		var x DoorVector
		if json.Unmarshal([]byte(input), &x) == nil {
			t.Errorf("accepted incomplete or inexact survey %s", input)
		}
	}
}
