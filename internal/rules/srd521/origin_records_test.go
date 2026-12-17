package srd521

import (
	"slices"
	"strings"
	"testing"
)

func TestOriginScores(t *testing.T) {
	for _, r := range backgroundsCatalogue(t).Records {
		if !strings.HasSuffix(r.ID, "/ability-increases") {
			continue
		}
		for _, o := range r.Options {
			a := AbilityRecord{Method: "standard", Background: strings.TrimSuffix(strings.TrimPrefix(r.ID, backgroundID+"choice/"), "/ability-increases"), Base: map[string]int{}, Increases: map[string]int{}}
			for i, name := range abilityNames {
				a.Base[name] = []int{8, 15, 10, 12, 14, 13}[i]
			}
			for key, n := range o.Quantities {
				a.Increases[strings.TrimPrefix(key, backgroundKey+"abilities/")] = n
			}
			scores, err := a.Scores()
			if err != nil {
				t.Fatal(o.Key, err)
			}
			for name, v := range a.Base {
				if scores[name] != v+a.Increases[name] {
					t.Fatal(o.Key)
				}
			}
		}
	}
	a := AbilityRecord{Method: "point-cost", Background: "soldier", Base: map[string]int{}, Increases: map[string]int{"strength": 2, "dexterity": 1}}
	check := func(valid bool) {
		t.Helper()
		if _, err := a.Scores(); (err == nil) != valid {
			t.Fatalf("%+v: %v", a, err)
		}
	}
	for _, name := range abilityNames {
		a.Base[name] = 8
	}
	check(true)
	for _, name := range abilityNames[:3] {
		a.Base[name] = 15
	}
	check(true)
	a.Base["wisdom"] = 9
	check(false)
	a.Base["wisdom"] = 7
	check(false)
	a.Method = "random"
	a.Rolls = slices.Repeat([]int{1, 1, 1, 1}, 6)
	copy(a.Rolls, []int{6, 6, 6, 1})
	for _, name := range abilityNames {
		a.Base[name] = 3
	}
	check(false)
	a.Base["strength"] = 18
	check(true)
	a.Rolls[3] = 0
	check(false)
	a.Rolls[3] = 7
	check(false)
	a.Rolls[3] = 1
	a.Increases = map[string]int{"wisdom": 1, "strength": 2}
	check(false)
	a.Increases = map[string]int{"strength": 3}
	check(false)
	a.Rolls = a.Rolls[:23]
	check(false)
}

func TestOriginLanguageHistory(t *testing.T) {
	for i, name := range []string{"Common Sign Language", "Draconic", "Dwarvish", "Dwarvish", "Elvish", "Elvish", "Giant", "Gnomish", "Goblin", "Halfling", "Halfling", "Orc"} {
		got, done, err := CreationLanguages([]LanguageStep{{name, i + 1}})
		if err != nil || done || len(got) != 2 || got[1].Language != name || got[1].SourceID != languageTableSource {
			t.Fatal(i, got, err)
		}
	}
	history := []LanguageStep{{"Halfling", 10}, {"Halfling", 11}}
	if got, done, err := CreationLanguages(history); err != nil || done || len(got) != 2 {
		t.Fatal(got, err)
	}
	got, done, err := CreationLanguages(append(history, LanguageStep{"Dwarvish", 4}))
	if err != nil || !done || len(got) != 3 || got[0].Language != "Common" || got[2].Language != "Dwarvish" {
		t.Fatal(got, err)
	}
	for _, bad := range [][]LanguageStep{{{"Common", 0}}, {{"Infernal", 0}}, {{"Orc", 13}}, {{"Elvish", 4}}, {{"Orc", 0}, {"Orc", 0}}, {{"Elvish", 0}, {"Orc", 0}, {"Giant", 0}}} {
		if _, _, err := CreationLanguages(bad); err == nil {
			t.Fatal(bad)
		}
	}
	for _, name := range []string{"Lawful Evil", "Neutral Evil", "Chaotic Evil"} {
		if AlignmentAllowed(name, false) || !AlignmentAllowed(name, true) {
			t.Fatal(name)
		}
	}
	if AlignmentAllowed("Unaligned", true) || !AlignmentAllowed("Neutral Good", false) {
		t.Fatal("alignment")
	}
}

func TestOriginAssignmentMethods(t *testing.T) {
	for _, method := range []string{"point-cost", "random"} {
		o := OriginRecord{Version: "5.2.1", Background: "sage", Method: method}
		if method == "random" {
			o.Rolls = slices.Repeat([]int{1, 2, 3, 3}, 6)
		}
		for _, name := range abilityNames {
			if err := o.Confirm("assign-"+name+"-8", nil, false); err != nil {
				t.Fatal(method, err)
			}
		}
		if err := o.Confirm("increase-all-three", nil, false); err != nil {
			t.Fatal(err)
		}
		scores, err := o.FinalScores()
		if err != nil || scores["constitution"] != 9 || scores["strength"] != 8 {
			t.Fatal(scores, err)
		}
		if o.Confirm("increase-all-three", nil, false) == nil {
			t.Fatal("duplicate adjustment")
		}
	}
}

func TestOriginLanguageSourceCompatibility(t *testing.T) {
	rows, complete, err := CreationLanguages([]LanguageStep{{"Dwarvish", 4}, {"Halfling", 11}})
	if err != nil || !complete || len(rows) != 3 || rows[1].Language != "Dwarvish" || rows[2].Language != "Halfling" {
		t.Fatal(rows, err)
	}
	saved := slices.Clone(rows)
	for i, row := range rows {
		if row.SourceID != "srd-5.2.1:mechanic/languages/character-creation-tables" {
			t.Fatal(row)
		}
		saved[i].SourceID = prefix + "languages/character-creation-tables"
	}
	if !matchingLanguageSources(rows, saved) {
		t.Fatal("legacy source rejected")
	}
	saved[1].SourceID += "x"
	if matchingLanguageSources(rows, saved) {
		t.Fatal("unknown source accepted")
	}
}
