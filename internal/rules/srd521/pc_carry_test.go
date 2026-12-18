package srd521

import "testing"

func TestCreatureCarryCapacity(t *testing.T) {
	for _, tc := range []struct {
		size string
		want Pounds
	}{{"tiny", Pounds{45, 2}}, {"small", WholePounds(45)}, {"medium", WholePounds(45)}, {"large", WholePounds(90)}, {"huge", WholePounds(180)}, {"gargantuan", WholePounds(360)}} {
		got, err := CreatureCarryCapacity(3, tc.size)
		if err != nil || got != tc.want || got.GreaterThan(tc.want) || !got.Add(Pounds{1, 50}).GreaterThan(tc.want) {
			t.Fatalf("%s: %+v %v", tc.size, got, err)
		}
	}
	if _, err := CreatureCarryCapacity(16, ""); err == nil {
		t.Fatal("unknown size accepted")
	}
	if _, err := CreatureCarryCapacity(0, "medium"); err == nil {
		t.Fatal("unknown score accepted")
	}
	if got := CoinWeight(Coins{GP: 50, CP: 1}); got != (Pounds{51, 50}) {
		t.Fatal(got)
	}
}
func TestForestForagingSource(t *testing.T) {
	distance, good, qty := 5280, false, 3
	route := TravelRoute{Profile: TravelRouteProfile, DistanceFeet: &distance, GoodRoad: &good, Terrain: "forest", ForestCheck: "foraging", ForageRations: &qty}
	p, err := PlanTravel(route, PaceNormal)
	if err != nil || p.CheckDC != 10 || p.CheckSkill != "survival" || p.TravelRoll().Ability != "wisdom" {
		t.Fatalf("%+v %v", p, err)
	}
	route.ForageRations = nil
	if _, err = PlanTravel(route, PaceNormal); err == nil {
		t.Fatal("missing yield accepted")
	}
	route.ForageRations = &qty
	route.Terrain = "hill"
	if _, err = PlanTravel(route, PaceNormal); err == nil {
		t.Fatal("wrong forest accepted")
	}
}
