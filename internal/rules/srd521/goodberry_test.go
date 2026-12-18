package srd521

import "testing"

func TestGoodberryDayCoverage(t *testing.T) {
	for _, c := range []struct {
		starts []int
		want   bool
	}{{nil, false}, {[]int{0}, true}, {[]int{1}, false}, {[]int{0, 1}, true}, {[]int{0, 86400}, true}} {
		if got := CoversGoodberryDay(0, 86400, c.starts); got != c.want {
			t.Fatalf("%v = %v", c.starts, got)
		}
	}
	if CoversGoodberryDay(86400, 172800, []int{28800}) || !CoversGoodberryDay(86400, 172800, []int{28800, 100000}) {
		t.Fatal("partial/adjacent or overlapping intervals")
	}
}
