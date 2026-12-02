package srd521

import "testing"

// #390: Punch and Grab is a damage entry's last part, never with the Bonus
// Action, a Flurry or another rider; Fast Wrestler frees the drag of a
// creature the grappler's size or smaller only.
func TestGrapplerEntriesAndDrag(t *testing.T) {
	for entry, want := range map[string]bool{
		"damage+grab": true, "damage+dex+grab": true, "martial-arts+grab": true,
		"damage+grab+dex": false, "damage+grab+grab": false, "grapple+grab": false, "shove-prone+grab": false,
		"damage+bonus+grab": false, "martial-arts+flurry+grab": false, "martial-arts+stun+grab": false, "damage-reckless+brutal-hamstring-blow+grab": false,
	} {
		c, ok := ParseUnarmedEntry(entry)
		if ok != want || (ok && !c.Grab) {
			t.Errorf("%s: %v %+v", entry, ok, c)
		}
	}
	for _, tc := range []struct {
		grappler, grappled string
		ordinary, feat     int
	}{
		{"medium", "medium", 1, 0},
		{"medium", "small", 1, 0},
		{"medium", "tiny", 0, 0},
		{"medium", "large", 1, 1},
		{"large", "huge", 1, 1},
	} {
		if got, err := GrappleDragExtra(tc.grappler, tc.grappled); err != nil || got != tc.ordinary {
			t.Errorf("%+v: ordinary %d %v", tc, got, err)
		}
		if got, err := GrapplerDragExtra(tc.grappler, tc.grappled); err != nil || got != tc.feat {
			t.Errorf("%+v: Grappler %d %v", tc, got, err)
		}
	}
	if _, err := GrapplerDragExtra("", "medium"); err == nil {
		t.Error("unknown size priced")
	}
}
