package srd521

import "testing"

// Studied Attacks needs a Fighter of level 13 and a roll that missed.
func TestStudiedAttacksOpensOnlyOnAMissFromFighter13(t *testing.T) {
	for level, want := range map[int]bool{12: false, 13: true, 20: true} {
		_, sheet := fighterSheet(t, level, 10, nil)
		if got := HasFeature(sheet, FeatureStudiedAttacks); got != want {
			t.Errorf("level %d: feature %v", level, got)
		}
		if got := StudiedAttacksOpens(sheet, "miss"); got != want {
			t.Errorf("level %d: opens on a miss %v", level, got)
		}
		// A hit, a Critical Hit and an unknown outcome open nothing.
		for _, outcome := range []string{"hit", "critical-hit", "", "unknown"} {
			if StudiedAttacksOpens(sheet, outcome) {
				t.Errorf("level %d: opened on %q", level, outcome)
			}
		}
	}
	// No other class and no forged capability opens one.
	for _, name := range []string{"barbarian18", "monk7"} {
		if StudiedAttacksOpens(newFeatureBuild(t, name).sheet(), "miss") {
			t.Errorf("%s opened a window", name)
		}
	}
	_, forged := fighterSheet(t, 13, 10, nil)
	forged.Capabilities = nil
	if StudiedAttacksOpens(forged, "miss") || StudiedAttacksOpens(nil, "miss") {
		t.Error("opened without the feature")
	}
}
