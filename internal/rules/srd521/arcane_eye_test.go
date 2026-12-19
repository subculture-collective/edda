package srd521

import (
	"testing"

	"github.com/google/uuid"
)

func TestArcaneEyeRulingBounds(t *testing.T) {
	location := uuid.New()
	near, far := 30, 31
	if !(ArcaneEyeRuling{Location: location, DistanceFeet: &near, Visible: true, Light: "dark", Obscurement: "none"}).Valid(true) {
		t.Fatal("visible point at 30 feet should be valid")
	}
	for _, r := range []ArcaneEyeRuling{{Location: location, DistanceFeet: &far, Visible: true, Light: "dark", Obscurement: "none"}, {Location: location, DistanceFeet: &near, Light: "dark", Obscurement: "none"}} {
		if r.Valid(true) {
			t.Fatalf("accepted %+v", r)
		}
	}
	cast, route, solid, inch := uuid.New(), uuid.New(), true, 1.0
	if !(ArcaneEyeRuling{Cast: cast, Route: route, Location: location, DistanceFeet: &near, SolidBarrier: &solid, OpeningInches: &inch, Light: "dark", Obscurement: "none"}).Valid(false) {
		t.Fatal("one-inch opening should allow a bounded move")
	}
	half := 0.5
	if (ArcaneEyeRuling{Cast: cast, Route: route, Location: location, DistanceFeet: &near, SolidBarrier: &solid, OpeningInches: &half, Light: "dark", Obscurement: "none"}).Valid(false) {
		t.Fatal("half-inch opening accepted")
	}
	if !ArcaneEyeSees(30, "dark", "none") || ArcaneEyeSees(31, "dark", "none") {
		t.Fatal("darkvision range")
	}
	if (ArcaneEyeRuling{Location: location, Visible: true}).Valid(true) {
		t.Fatal("missing placement distance")
	}
	if (ArcaneEyeRuling{Location: location, Visible: true, DistanceFeet: &near, SightFeet: &far, Light: "dark", Obscurement: "none", Observation: "secret"}).Valid(true) {
		t.Fatal("darkness disclosed beyond the sensor's range")
	}
	if !(ArcaneEyeRuling{Location: location, Visible: true, DistanceFeet: &near, SightFeet: &far, Light: "bright", Obscurement: "none", Observation: "sunlit path"}).Valid(true) {
		t.Fatal("limited ordinary sight to Darkvision range")
	}
}
