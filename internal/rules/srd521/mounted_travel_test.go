package srd521

import "testing"

func TestMountedTravelExactDistances(t *testing.T) {
	road := false
	for _, p := range []struct {
		pace  string
		miles int
	}{{PaceFast, 8}, {PaceNormal, 6}, {PaceSlow, 4}} {
		feet := p.miles * 5280
		route := TravelRoute{Profile: TravelRouteProfile, DistanceFeet: &feet, Terrain: "grassland", GoodRoad: &road}
		plan, err := PlanMountedHour(route, p.pace)
		if err != nil || plan == nil || !plan.Mounted || plan.Seconds != 3600 || plan.DistanceFeet != feet || plan.MilesPerHour != p.miles {
			t.Fatalf("%v %v", plan, err)
		}
		feet++
		if _, err := PlanMountedHour(route, p.pace); err == nil {
			t.Fatal("accepted unequal distance")
		}
		feet--
		if _, err := PlanTravel(route, p.pace); err == nil {
			t.Fatal("ordinary pace doubled")
		}
	}
	feet := 6 * 5280
	route := TravelRoute{Profile: TravelRouteProfile, DistanceFeet: &feet, Terrain: "mountain", GoodRoad: &road}
	if _, err := PlanMountedHour(route, PaceNormal); err == nil {
		t.Fatal("mounted bypassed terrain cap")
	}
	road = true
	if p, err := PlanMountedHour(route, PaceNormal); err != nil || p.MaximumPace != PaceNormal {
		t.Fatal("printed road pace cap", p, err)
	}
	n := 10000
	route.AltitudeFeet = &n
	if _, err := PlanMountedHour(route, PaceNormal); err == nil {
		t.Fatal("unqualified altitude")
	}
}
