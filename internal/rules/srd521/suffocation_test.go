package srd521

import "testing"

func TestSuffocationBreathBoundaries(t *testing.T) {
	for _, tc := range []struct{ mod, limit int }{{-3, 30}, {-1, 30}, {0, 60}, {2, 180}, {5, 360}} {
		limit := BreathLimitSeconds(tc.mod)
		if limit != tc.limit || SuffocationDue(AirlessMode, 100, limit, 100+limit-1) || !SuffocationDue(AirlessMode, 100, limit, 100+limit) || !SuffocationDue(ChokingMode, 100, limit, 100) {
			t.Fatal(tc)
		}
	}
}
