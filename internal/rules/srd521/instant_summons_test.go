package srd521

import (
	"github.com/google/uuid"
	"testing"
)

func TestInstantSummonsMarkExactBoundaries(t *testing.T) {
	yes, no := true, false
	seconds, dim := 660, 72
	x := SummonsObjectTouch{Touch: SummonsItemTouch{ItemID: uuid.New(), Seconds: &seconds, Continuous: &yes}, LongestInches: &dim}
	if !SummonsObjectEligible(x, WholePounds(10), 660) || SummonsObjectEligible(x, Pounds{Numerator: 161, Denominator: 16}, 660) {
		t.Fatal("weight boundary")
	}
	dim = 73
	if SummonsObjectEligible(x, WholePounds(10), 660) {
		t.Fatal("dimension")
	}
	dim = 72
	seconds = 659
	if SummonsObjectEligible(x, WholePounds(10), 660) || !SummonsObjectEligible(x, WholePounds(10), 60) {
		t.Fatal("ritual touch")
	}
	x.Touch.Continuous = &no
	if SummonsObjectEligible(x, WholePounds(10), 60) {
		t.Fatal("interrupted touch")
	}
}
