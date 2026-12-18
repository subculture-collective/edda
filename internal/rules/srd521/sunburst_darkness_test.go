package srd521

import "testing"

func TestSunburstDarknessRelation(t *testing.T) {
	for _, x := range []struct {
		feet int
		want string
	}{{-1, ""}, {0, "contained"}, {45, "contained"}, {46, "partial"}, {74, "partial"}, {75, "disjoint"}, {76, "disjoint"}} {
		if got := SunburstDarknessRelation(x.feet); got != x.want {
			t.Fatalf("%d: %s want %s", x.feet, got, x.want)
		}
	}
}
