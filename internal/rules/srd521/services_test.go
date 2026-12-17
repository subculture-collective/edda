package srd521

import "testing"

func TestServicePrices(t *testing.T) {
	for _, x := range []struct {
		kind          string
		pro           bool
		n, rate, want int64
	}{
		{"skilled", true, 3, 200, 600}, {"skilled", true, 3, 500, 1500}, {"untrained", false, 5, 20, 100}, {"messenger", false, 25, 2, 50},
		{"skilled", true, 3, 100, 0}, {"untrained", true, 1, 200, 0}, {"messenger", false, 0, 2, 0}, {"untrained", false, -1, 20, 0}, {"skilled", true, MaxCoinPriceCP, 200, 0}, {"unknown", false, 1, 500, 0},
	} {
		if got, err := HirelingPrice(x.kind, x.pro, x.n, x.rate); got != x.want || (err != nil) != (x.want == 0) {
			t.Fatal(x, got, err)
		}
	}
	for _, x := range []struct {
		place           string
		level, slot     int
		component, want int64
	}{
		{"village", 0, 0, 0, 30}, {"village", 1, 1, 0, 50}, {"village", 1, 1, 100, 150}, {"village", 2, 2, 0, 200}, {"town", 3, 3, 300, 600}, {"town", 3, 3, 500, 800}, {"town", 4, 4, 0, 2000}, {"town", 5, 5, 123, 2123}, {"city", 6, 6, 0, 20000}, {"city", 7, 7, 0, 20000}, {"city", 8, 8, 0, 20000}, {"city", 9, 9, 0, 100000},
		{"village", 3, 3, 300, 0}, {"town", 6, 6, 0, 0}, {"town", 9, 9, 0, 0}, {"city", 10, 10, 0, 0}, {"", 1, 1, 0, 0}, {"city", 1, 2, 0, 0}, {"city", 1, 1, -1, 0}, {"city", 1, 1, MaxCoinPriceCP, 0},
	} {
		if got, err := SpellServicePrice(x.place, x.level, x.slot, x.component*100); got != 100*x.want || (err != nil) != (x.want == 0) {
			t.Fatal(x, got, err)
		}
	}
}
