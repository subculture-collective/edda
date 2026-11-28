package srd521

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// fighterPerception projects the level 1 Fighter with the given Wisdom and
// proficient skills.
func fighterPerception(t *testing.T, wisdom int, skills ...string) *CharacterSheet {
	t.Helper()
	stats := editFixture(t, "fighter1.json", func(build map[string]any) {
		build["abilities"].(map[string]any)["wisdom"] = wisdom
		build["skills"] = append([]string{}, skills...)
	})
	sheet, err := Project(stats, 1, 12, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

// editFixture returns a testdata fixture with its srd521 build edited.
func editFixture(t *testing.T, name string, edit func(map[string]any)) []byte {
	t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal(readFixture(t, name), &envelope); err != nil {
		t.Fatal(err)
	}
	edit(envelope["srd521"].(map[string]any))
	data, err := json.Marshal(envelope)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestPassivePerceptionSourceExamples(t *testing.T) {
	for _, tc := range []struct {
		name   string
		wisdom int
		skills []string
		want   int
		terms  []int
	}{
		{"source example: Wisdom 15 and proficient", 15, []string{"perception"}, 14, []int{10, 2, 2}},
		{"Wisdom 15 without proficiency", 15, nil, 12, []int{10, 2}},
		{"Wisdom 8 without proficiency", 8, nil, 9, []int{10, -1}},
		// Neither Insight nor Investigation stands in for Perception.
		{"proficient only in Insight and Investigation", 15, []string{"insight", "investigation"}, 12, []int{10, 2}},
	} {
		got := fighterPerception(t, tc.wisdom, tc.skills...).PassivePerception
		var terms []int
		for _, term := range got.Derivation {
			terms = append(terms, term.Value)
			if term.SourceID == "" || term.Label == "" {
				t.Fatalf("%s: unsourced term %+v", tc.name, term)
			}
		}
		if got.Value.Value != tc.want || !reflect.DeepEqual(terms, tc.terms) || got.Unavailable != nil {
			t.Fatalf("%s: %+v", tc.name, got)
		}
		if got.Derivation[0].SourceID != "srd-5.2.1:content/rules-glossary/passive-perception" {
			t.Fatalf("%s: base source %+v", tc.name, got.Derivation[0])
		}
	}
}

func TestPassivePerceptionAdvantageAndDisadvantage(t *testing.T) {
	sheet := fighterPerception(t, 15, "perception")
	advantage := PerceptionSource{Label: "declared Advantage", SourceID: "test:advantage", Effect: PerceptionAdvantage}
	disadvantage := PerceptionSource{Label: "declared Disadvantage", SourceID: "test:disadvantage", Effect: PerceptionDisadvantage}
	for _, tc := range []struct {
		name    string
		sources []PerceptionSource
		want    int
		terms   int
	}{
		{"none", nil, 14, 3},
		{"Advantage is +5, the source's own 19", []PerceptionSource{advantage}, 19, 4},
		{"two Advantage sources count once", []PerceptionSource{advantage, advantage}, 19, 4},
		{"Disadvantage is -5", []PerceptionSource{disadvantage}, 9, 4},
		{"both cancel", []PerceptionSource{advantage, disadvantage, advantage}, 14, 5},
	} {
		got := ProjectPassivePerception(sheet.Skills["perception"], tc.sources...)
		if got.Value.Value != tc.want || len(got.Derivation) != tc.terms || got.Unavailable != nil {
			t.Fatalf("%s: %+v", tc.name, got)
		}
	}
	// An unknown contributor is listed and left out of the total.
	got := ProjectPassivePerception(sheet.Skills["perception"], PerceptionSource{Label: "Strange lens", SourceID: "test:lens", Effect: "add-1d4"})
	if got.Value.Value != 14 || len(got.Derivation) != 3 || len(got.Unavailable) != 1 || !strings.HasPrefix(got.Unavailable[0], "Strange lens:") {
		t.Fatalf("unknown contributor: %+v", got)
	}
	// Projecting never changes the Perception modifier it reads.
	if sheet.Skills["perception"].Value != 4 || len(sheet.Skills["perception"].Derivation) != 2 {
		t.Fatalf("Perception modifier changed: %+v", sheet.Skills["perception"])
	}
}

func TestPassivePerceptionIsDerivedFromCommittedInputsOnly(t *testing.T) {
	// A saved or client-written score is not an input.
	stats := editFixture(t, "fighter1.json", func(build map[string]any) {
		build["passive_perception"] = 99
	})
	sheet, err := Project(stats, 1, 12, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.PassivePerception.Value.Value != 13 {
		t.Fatalf("stored score used: %+v", sheet.PassivePerception)
	}
	// One proficiency adds the bonus once; a repeated one is refused.
	stats = editFixture(t, "fighter1.json", func(build map[string]any) {
		build["skills"] = []string{"perception", "perception"}
	})
	if _, err := Project(stats, 1, 12, 12, 0); err == nil {
		t.Fatal("accepted Perception proficiency from two sources")
	}
	// Proficiency Bonus +2 to +3 between level 4 and level 5 moves 14 to 15.
	for level, want := range map[int]int{4: 14, 5: 15} {
		hp := map[int]int{4: 41, 5: 50}[level]
		sheet, err := Project(readFixture(t, "barbarian5_fast_movement.json"), level, hp, hp, 6500)
		if level == 4 {
			sheet, err = Project(readFixture(t, "barbarian5_fast_movement.json"), level, hp, hp, 2700)
		}
		if err != nil || sheet.PassivePerception.Value.Value != want {
			t.Fatalf("level %d: %v %+v", level, err, sheet)
		}
	}
	// It is sent with the sheet, with its source terms.
	data, err := json.Marshal(sheet)
	if err != nil || !strings.Contains(string(data), `"passive_perception":{"value":13,"derivation":[{"label":"Passive Perception base"`) {
		t.Fatalf("wire sheet: %v %s", err, data)
	}
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
