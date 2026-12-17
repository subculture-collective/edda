package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

func TestScoreSelectionLimits(t *testing.T) {
	b, err := SupportedBuildForConcept("Human Fighter", "Soldier")
	if err != nil {
		t.Fatal(err)
	}
	stats, err := b.Stats()
	if err != nil {
		t.Fatal(err)
	}
	step := func(id string, valid bool) {
		t.Helper()
		next, _, err := AdvanceStartingScores(stats, id, nil)
		if (err == nil) != valid {
			t.Fatalf("%s: %v", id, err)
		}
		if valid {
			stats = next
		}
	}
	step("method-standard", false)
	b.ScorePolicy = ScorePolicy{PointCost: true}
	stats, err = b.Stats()
	if err != nil {
		t.Fatal(err)
	}
	step("method-standard", false)
	step("roll-abilities", false)
	step("method-point-cost", true)
	step("assign-strength-7", false)
	step("assign-dexterity-8", false)
	step("assign-strength-15", true)
	step("assign-dexterity-15", true)
	step("assign-constitution-15", true)
	step("assign-intelligence-9", false)
	step("increase-all-three", false)
	b.ScorePolicy = ScorePolicy{Standard: true}
	stats, err = b.Stats()
	if err != nil {
		t.Fatal(err)
	}
	step("method-standard", true)
	step("assign-strength-15", true)
	step("assign-dexterity-15", false)
	step("method-standard", false)
}

func TestConflictingScoreRecords(t *testing.T) {
	b, err := SupportedBuildForConcept("Human Fighter", "Soldier")
	if err != nil {
		t.Fatal(err)
	}
	b.ScorePolicy = ScorePolicy{Random: true, Standard: true, PointCost: true}
	stats, err := b.Stats()
	if err != nil {
		t.Fatal(err)
	}
	var env map[string]json.RawMessage
	if err := json.Unmarshal(stats, &env); err != nil {
		t.Fatal(err)
	}
	var creation map[string]json.RawMessage
	if err := json.Unmarshal(env["srd521_creation"], &creation); err != nil {
		t.Fatal(err)
	}
	// A completed roll set with exactly the provisional scores must not
	// permit a second generation even if an old policy was restored.
	a, err := fixedAssignment("fighter")
	if err != nil {
		t.Fatal(err)
	}
	record := startingScores{Method: "random", Base: a.Base, Increases: a.Increases, Source: a.adjustmentSource(), Rolls: []int{6, 5, 4, 1, 6, 5, 3, 1, 6, 4, 3, 1, 4, 3, 1, 1, 4, 3, 3, 1, 4, 4, 4, 1}}
	creation["ability_scores"], err = json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	env["srd521_creation"], err = json.Marshal(creation)
	if err != nil || startingScoreSummary(env["srd521_creation"], "fighter") == "" {
		t.Fatal("bad test record")
	}
	stats, err = json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := AdvanceStartingScores(stats, "method-standard", nil); err == nil {
		t.Error("reopened generation")
	}
	if lines := PrivateOriginResults(stats); len(lines) > 0 {
		t.Error("conflicting dice displayed")
	}
	if _, err := Project(stats, 1, 12, 12, 0); err == nil {
		t.Error("ambiguous record projected")
	}
}

func TestCreationScoreBounds(t *testing.T) {
	for score, want := range []int{-4, -3, -3, -2, -2, -1, -1, 0, 0, 1, 1, 2, 2, 3, 3, 4, 4, 5} {
		if got := abilityModifier(score + 3); got != want {
			t.Fatalf("%d gave %d, want %d", score+3, got, want)
		}
	}
	a := AbilityRecord{Method: "random", Background: "soldier", Base: map[string]int{}, Increases: map[string]int{"strength": 2, "constitution": 1}, Rolls: slices.Repeat([]int{6, 6, 6, 2}, 6)}
	for _, name := range abilityNames {
		a.Base[name] = 18
	}
	if scores, err := a.Scores(); err != nil || scores["strength"] != 20 {
		t.Fatal(scores, err)
	}
	for _, rolls := range [][]int{a.Rolls[:20], append(slices.Clone(a.Rolls), 1, 1, 1, 1), slices.Repeat(a.Rolls, 2)} {
		bad := a
		bad.Rolls = rolls
		if _, err := bad.Scores(); err == nil {
			t.Fatal("accepted", len(rolls), "dice")
		}
	}
	for _, increase := range []map[string]int{{"strength": 3}, {"strength": 2, "constitution": 1, "dexterity": 1}, {"strength": 2, "wisdom": 1}} {
		bad := a
		bad.Increases = increase
		if _, err := bad.Scores(); err == nil {
			t.Fatal("accepted", increase)
		}
	}
}
