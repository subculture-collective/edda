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
	if !slices.Contains(lines, "Class: Fighter") || slices.Contains(lines, "Condition: Prone") {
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
