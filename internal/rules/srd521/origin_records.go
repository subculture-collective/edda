package srd521

import (
	"errors"
	"slices"
)

// SRD 5.2.1 pp. 20–22, 83 (adapted, see Attribution). These are
// deterministic records only. No client roll or GM decision is authoritative.
type AbilityRecord struct {
	Method     string
	Rolls      []int
	Base       map[string]int
	Background string
	Increases  map[string]int
}

var backgroundAbilities = map[string][3]string{
	"acolyte":  {"intelligence", "wisdom", "charisma"},
	"criminal": {"dexterity", "constitution", "intelligence"},
	"sage":     {"constitution", "intelligence", "wisdom"},
	"soldier":  {"strength", "dexterity", "constitution"},
}

// RolledScores rebuilds the six assignable totals from trusted dice.
func RolledScores(dice []int) ([]int, error) {
	if len(dice) != 24 {
		return nil, errors.New("expected six groups of four dice")
	}
	var totals []int
	for group := range slices.Chunk(dice, 4) {
		sum, low := 0, 6
		for _, d := range group {
			if d < 1 || d > 6 {
				return nil, errors.New("invalid ability die")
			}
			sum += d
			low = min(low, d)
		}
		totals = append(totals, sum-low)
	}
	return totals, nil
}

// Scores validates the entire assignment before applying one background.
func (a AbilityRecord) Scores() (map[string]int, error) {
	invalid := errors.New("invalid creation ability assignment")
	allowed, ok := backgroundAbilities[a.Background]
	if !ok || len(a.Base) != 6 || a.Method != "random" && len(a.Rolls) > 0 {
		return nil, invalid
	}
	var expected []int
	switch a.Method {
	case "standard":
		expected = []int{8, 10, 12, 13, 14, 15}
	case "random":
		var err error
		expected, err = RolledScores(a.Rolls)
		if err != nil {
			return nil, err
		}
		slices.Sort(expected)
	case "point-cost":
	default:
		return nil, invalid
	}
	costs := [...]int{0, 1, 2, 3, 4, 5, 7, 9}
	spent, total := 0, 0
	var assigned []int
	out := map[string]int{}
	for _, name := range abilityNames {
		score := a.Base[name]
		if score < 3 || score > 18 {
			return nil, invalid
		}
		if a.Method == "point-cost" {
			if score < 8 || score > 15 {
				return nil, invalid
			}
			spent += costs[score-8]
		}
		assigned = append(assigned, score)
		out[name] = score
	}
	slices.Sort(assigned)
	if spent > 27 || expected != nil && !slices.Equal(assigned, expected) {
		return nil, invalid
	}
	for name, n := range a.Increases {
		if !slices.Contains(allowed[:], name) || n < 1 || n > 2 || out[name]+n > 20 {
			return nil, invalid
		}
		total += n
		out[name] += n
	}
	if total != 3 {
		return nil, invalid
	}
	return out, nil
}

// LanguageStep keeps each explicit choice or trusted roll, including repeats.
// A zero roll denotes a manual choice.
type LanguageStep struct {
	Language string
	Roll     int
}

// CreationLanguages replays a partial history. A repeated roll consumes a
// step but leaves the slot open. The caller must require complete to finish.
func CreationLanguages(history []LanguageStep) (records []LanguageProvenance, complete bool, err error) {
	rows := [...]int{1, 2, 3, 3, 4, 4, 5, 6, 7, 8, 8, 9}
	records = []LanguageProvenance{{"Common", "creation", languageTableSource}}
	for _, step := range history {
		index := slices.Index(StandardLanguages, step.Language)
		if len(records) == 3 || index <= 0 || step.Roll < 0 || step.Roll > len(rows) || step.Roll != 0 && rows[step.Roll-1] != index {
			return nil, false, errors.New("invalid creation language")
		}
		if len(records) == 2 && records[1].Language == step.Language {
			if step.Roll == 0 {
				return nil, false, errors.New("choose a distinct language")
			}
			continue
		}
		records = append(records, LanguageProvenance{step.Language, "creation", languageTableSource})
	}
	return records, len(records) == 3, nil
}

// AlignmentAllowed requires an approval supplied by the trusted owner.
func AlignmentAllowed(name string, approved bool) bool {
	switch name {
	case "Lawful Good", "Neutral Good", "Chaotic Good", "Lawful Neutral", "Neutral", "Chaotic Neutral":
		return true
	case "Lawful Evil", "Neutral Evil", "Chaotic Evil":
		return approved
	}
	return false
}
