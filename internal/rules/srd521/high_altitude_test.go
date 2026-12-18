package srd521

import "testing"

func TestAltitudeBoundaries(t *testing.T) {
	for _, tc := range []struct {
		feet, days int
		native     bool
		mult       int
	}{{9999, 0, false, 1}, {10000, 29, false, 2}, {10000, 30, false, 1}, {20000, 30, false, 1}, {20001, 30, false, 2}, {20001, 29, true, 2}, {20001, 30, true, 1}} {
		if got := AltitudeTravelMultiplier(tc.feet, tc.days*TravelCalendarSeconds, tc.native); got != tc.mult {
			t.Fatalf("%+v got %d", tc, got)
		}
	}
	ledger, _, err := AdvanceAltitudeTravel(nil, 28800, 4*3600, 2)
	if err != nil || ledger.Seconds != 4*3600 || ledger.BurdenOn(43200) != 8*3600 || ledger.Validate() != nil {
		t.Fatal(ledger, err)
	}
	next, b, err := AdvanceAltitudeTravel(ledger, 43200, 1800, 2)
	if err != nil || next.Seconds != 16200 || next.AltitudeSeconds != 16200 || len(b) != 1 || b[0].Hour != 9 || b[0].DC != 11 || b[0].At != 45000 {
		t.Fatal(next, b, err)
	}
	// Midnight splits actual time and burden without charging the new day
	// for previous day's high-altitude minutes.
	rollover, boundaries, err := AdvanceAltitudeTravel(nil, TravelCalendarSeconds-900, 1800, 2)
	if err != nil || len(boundaries) != 0 || len(rollover.Previous) != 1 || rollover.Previous[0].Seconds != 900 || rollover.Previous[0].AltitudeSeconds != 900 || rollover.Day != 2 || rollover.BurdenOn(TravelCalendarSeconds+900) != 1800 {
		t.Fatal(rollover, boundaries, err)
	}
}
