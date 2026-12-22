package srd521

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strings"
)

// These are the two fixed assignments already offered by guided creation
// and interview. A saved record documents the starting scores only. It
// never supplies current ability values or authorizes a different build.
func fixedAssignment(class string) (AbilityRecord, error) {
	a := AbilityRecord{Method: "standard", Increases: map[string]int{}}
	switch class {
	case "fighter":
		a.Background = "soldier"
		a.Base = map[string]int{"strength": 15, "dexterity": 14, "constitution": 13, "intelligence": 8, "wisdom": 10, "charisma": 12}
	case "cleric":
		a.Background = "acolyte"
		a.Base = map[string]int{"strength": 10, "dexterity": 12, "constitution": 14, "intelligence": 8, "wisdom": 15, "charisma": 13}
	default:
		return AbilityRecord{}, errors.New("unsupported creation class")
	}
	for _, name := range backgroundAbilities[a.Background] {
		a.Increases[name] = 1
	}
	return a, nil
}

func (a AbilityRecord) adjustmentSource() string {
	key := "all-three-1"
	if len(a.Increases) == 2 {
		var major, minor string
		for name, n := range a.Increases {
			if n == 2 {
				major = name
			} else {
				minor = name
			}
		}
		key = major + "-2-" + minor + "-1"
	}
	return "srd-5.2.1:mechanic/backgrounds/" + a.Background + "/ability-increases/" + key
}

type startingScores struct {
	Rolls     []int          `json:"rolls,omitempty"`
	Method    string         `json:"method"`
	Base      map[string]int `json:"base"`
	Increases map[string]int `json:"increases"`
	Source    string         `json:"source_id"`
}

func (b *SupportedBuild) startingScores() (startingScores, error) {
	if b.Class != "Fighter" && b.Class != "Cleric" {
		return startingScores{}, errors.New("unsupported creation class")
	}
	a, err := fixedAssignment(strings.ToLower(b.Class))
	if err != nil {
		return startingScores{}, err
	}
	scores, err := a.Scores()
	if err != nil || b.Origin != "Human" || strings.ToLower(b.Background) != a.Background || !maps.Equal(scores, b.Abilities) {
		return startingScores{}, errors.New("creation scores do not match supported background")
	}
	return startingScores{Method: a.Method, Base: a.Base, Increases: a.Increases, Source: a.adjustmentSource()}, nil
}

// Legacy characters have no record. Never infer a method from current
// scores or echo unvalidated metadata into the character sheet.
func startingScoreSummary(raw json.RawMessage, class string) string {
	if len(raw) == 0 {
		return ""
	}
	var creation struct {
		Origin     string          `json:"origin"`
		Background string          `json:"background"`
		Scores     *startingScores `json:"ability_scores"`
	}
	if json.Unmarshal(raw, &creation) != nil || creation.Scores == nil {
		return ""
	}
	a, err := fixedAssignment(class)
	r := creation.Scores
	if err != nil || SpeciesID(creation.Origin) == "" || strings.ToLower(creation.Background) != a.Background || r.Method != "standard" && r.Method != "point-cost" && r.Method != "random" {
		return ""
	}
	a.Rolls = r.Rolls
	a.Base, a.Method, a.Increases = r.Base, r.Method, r.Increases
	if _, err := a.Scores(); err != nil || r.Source != a.adjustmentSource() {
		return ""
	}
	method := "Standard Array"
	if a.Method == "random" {
		method = "Random Generation"
	}
	if a.Method == "point-cost" {
		method = "Point Cost"
	}
	var terms []string
	for _, name := range abilityNames {
		term := fmt.Sprintf("%s %d", strings.ToUpper(name[:3]), a.Base[name])
		if n := a.Increases[name]; n > 0 {
			term += fmt.Sprintf(" + %d", n)
		}
		terms = append(terms, term)
	}
	return fmt.Sprintf("Starting scores (%s, %s): %s", method, creation.Background, strings.Join(terms, ", "))
}
