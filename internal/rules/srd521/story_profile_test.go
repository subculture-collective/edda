package srd521

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

func TestStoryLines(t *testing.T) {
	raw, err := os.ReadFile("testdata/fighter1.json")
	if err != nil {
		t.Fatal(err)
	}
	lines := StoryLines(raw, 1, 12, 12, 0)
	if !slices.Contains(lines, "Class: Fighter") || !slices.Contains(lines, "Fight budget in XP: low 50, moderate 75, high 100") || slices.Contains(lines, "Condition: Prone") {
		t.Fatalf("lines: %q", lines)
	}
	var stats map[string]any
	if err := json.Unmarshal(raw, &stats); err != nil {
		t.Fatal(err)
	}
	stats["srd521_conditions"] = map[string]any{"prone": true}
	stats["srd521_exhaustion"] = map[string]any{"levels": []any{map[string]any{"id": "one", "source": trustedSourcePrefix + "test"}}}
	suffering, err := json.Marshal(stats)
	if err != nil {
		t.Fatal(err)
	}
	if lines := StoryLines(suffering, 1, 12, 12, 0); !slices.Contains(lines, "Condition: Prone") || !slices.Contains(lines, "Condition: Exhaustion, level 1") {
		t.Fatalf("lines: %q", lines)
	}
	if lines := StoryLines([]byte(`{"strength":12}`), 1, 12, 12, 0); len(lines) != 0 {
		t.Fatalf("an unreadable record gave %q", lines)
	}
}

func TestLevelReady(t *testing.T) {
	for _, tc := range []struct {
		level, xp int
		ready     bool
	}{{1, 299, false}, {1, 300, true}, {4, 6499, false}, {4, 6500, true}, {19, 355000, true}, {20, 999999, false}} {
		if got := LevelReady(tc.level, tc.xp); got != tc.ready {
			t.Errorf("level %d at %d XP: %v", tc.level, tc.xp, got)
		}
	}
}

func TestLeftGearLines(t *testing.T) {
	stats := []byte(`{"srd521_left_gear":[{"id":"a","slug":"hunting-trap","name":"Hunting Trap","location_id":"here","laid":true},{"id":"b","slug":"manacles","name":"Manacles","location_id":"here","holds":"x","holder":"Grik","fixed":true},{"id":"c","slug":"net","name":"Net","location_id":"here"},{"id":"d","slug":"caltrops","name":"Caltrops","location_id":"far","laid":true}]}`)
	want := []string{"the character's Hunting Trap: set out on the ground", "Grik is held by the character's Manacles, fastened to an Iron Spike", "the character's Net: left here"}
	if got := LeftGearLines(stats, "here"); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
