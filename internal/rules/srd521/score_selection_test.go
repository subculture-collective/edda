package srd521

import "testing"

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
