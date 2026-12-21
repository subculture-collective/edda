package game

import "testing"

func TestLocalRouteFactsOrdinaryLandOnly(t *testing.T) {
	const base = `"profile":"travel-route-v1","distance_feet":2640,"terrain":"grassland","good_road":true`
	if _, err := LocalRouteFacts([]byte("{" + base + "}")); err != nil {
		t.Fatal(err)
	}
	for _, extra := range []string{`"altitude_feet":10000`, `"special_hours":2`, `"forest_check":"foraging"`, `"scale":"hour"`, `"mounted":true`, `"bidirectional":true`} {
		if _, err := LocalRouteFacts([]byte("{" + base + "," + extra + "}")); err == nil {
			t.Fatalf("accepted %s", extra)
		}
	}
}
