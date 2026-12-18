package srd521

import "testing"

func TestDeepWaterBoundary(t *testing.T) {
	for _, tc := range []struct {
		depth, speed int
		save         bool
	}{{99, 0, false}, {100, 0, false}, {101, 0, true}, {101, 30, false}, {200, 40, false}} {
		if got := DeepWaterNeedsSave(tc.depth, tc.speed); got != tc.save {
			t.Fatalf("depth %d, speed %d: got %v", tc.depth, tc.speed, got)
		}
	}
}
