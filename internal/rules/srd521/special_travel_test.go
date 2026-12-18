package srd521

import "testing"

func TestTravelSpecialMovementSourceFormula(t *testing.T) {
	for _, tc := range []struct {
		speed, hours int
		pace         string
		feet         int
	}{
		{60, 1, PaceNormal, 6 * 5280}, {60, 8, PaceNormal, 48 * 5280}, {60, 8, PaceFast, 64 * 5280}, {60, 8, PaceSlow, 32 * 5280},
		{55, 1, PaceNormal, 29040}, {55, 8, PaceNormal, 44 * 5280}, {55, 8, PaceFast, 58 * 5280}, {55, 8, PaceSlow, 29 * 5280},
		{55, 1, PaceFast, 7 * 5280}, {55, 1, PaceSlow, 3 * 5280},
	} {
		feet, ok := SpecialTravelDistance(tc.speed, tc.hours, tc.pace)
		if !ok || feet != tc.feet {
			t.Fatalf("%+v got %d", tc, feet)
		}
		road := true
		r := TravelRoute{Profile: TravelRouteProfile, DistanceFeet: &feet, GoodRoad: &road, Terrain: "grassland", SpecialHours: &tc.hours}
		p, err := PlanSpecialTravel(r, tc.pace, tc.speed, false)
		if err != nil || p.Seconds != tc.hours*3600 || p.SpecialMPH != float64(tc.speed)/10 || p.DistanceFeet != tc.feet {
			t.Fatalf("%+v %v", p, err)
		}
	}
	feet := 8 * 5280
	hours := 1
	road := false
	r := TravelRoute{Profile: TravelRouteProfile, DistanceFeet: &feet, Terrain: "mountain", GoodRoad: &road, SpecialHours: &hours}
	if _, err := PlanSpecialTravel(r, PaceFast, 60, false); err == nil {
		t.Fatal("terrain exception inferred")
	}
	p, err := PlanSpecialTravel(r, PaceFast, 60, true)
	if err != nil || !p.TerrainException || p.MaximumPace != PaceFast {
		t.Fatal("qualified terrain exception", p, err)
	}
	if _, err := PlanTravel(r, PaceFast); err == nil {
		t.Fatal("ordinary travel accepted special route")
	}
	r.Scale = TravelScaleHour
	if ValidateSpecialRoute(r) == nil {
		t.Fatal("conflicting scales")
	}
}
