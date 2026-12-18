package srd521

import "testing"

func TestChampionCriticalMoveEntryIsCanonical(t *testing.T) {
	for _, want := range []int{5, 10, 15, 30} {
		entry := ChampionCriticalMoveEntry(TacticalShiftAway, want)
		if direction, got, ok := ParseChampionCriticalMoveEntry(entry); !ok || got != want || direction != TacticalShiftAway {
			t.Fatalf("%q: got %q %d, valid %t", entry, direction, got, ok)
		}
	}
	if direction, got, ok := ParseChampionCriticalMoveEntry(""); !ok || got != 0 || direction != "" {
		t.Fatalf("decline: got %q %d, valid %t", direction, got, ok)
	}
	for _, entry := range []string{"critical-move-away-0", "critical-move-away-7", "critical-move-away-05", "critical-move-away-", "critical-move-sideways-5", "move-away-5"} {
		if _, _, ok := ParseChampionCriticalMoveEntry(entry); ok {
			t.Fatalf("accepted malformed entry %q", entry)
		}
	}
}
