package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestNewSupportedMartialBuild(t *testing.T) {
	build, err := NewSupportedMartialBuild("Human", "Fighter", "Soldier")
	if err != nil {
		t.Fatal(err)
	}
	stats, err := build.Stats()
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := Project(stats, 1, 12, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Defenses["armor-class"].Value != 19 || sheet.Skills["athletics"].Value != 5 || sheet.Resources[0].Current != 2 || sheet.MaxHP.Value != 12 || build.OriginFeat != "Savage Attacker" || build.SpeciesFeat == "" || len(build.Proficiencies) != 8 || len(build.WeaponMastery) != 3 || build.Gold != 29 {
		t.Fatalf("unexpected derived build: AC=%d athletics=%d HP=%d build=%+v", sheet.Defenses["armor-class"].Value, sheet.Skills["athletics"].Value, sheet.MaxHP.Value, build)
	}
}

func TestNewSupportedMartialBuildRejectsIncompleteChoices(t *testing.T) {
	for _, tc := range []struct{ concept, background string }{{"elf fighter", "Soldier"}, {"Human Fighter", ""}, {"Human", "Soldier"}, {"Human Wizard Fighter", "Soldier"}, {"Human Wizard", "Soldier"}} {
		t.Run(tc.concept+tc.background, func(t *testing.T) {
			if _, err := MartialBuildForConcept(tc.concept, tc.background); err == nil {
				t.Fatal("unsupported build accepted")
			}
		})
	}
}

func TestSupportedCasterCreation(t *testing.T) {
	build, err := SupportedBuildForConcept("Human Cleric", "Acolyte")
	if err != nil {
		t.Fatal(err)
	}
	stats, err := build.Stats()
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := Project(stats, 1, 10, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(sheet.Spellcasting.Spells) != 10 || len(sheet.Resources) != 3 || sheet.Spellcasting.Choices.FeatUses != 1 || sheet.Spellcasting.Spells[1].Playable || sheet.Spellcasting.Modifier.Value != 3 || !sheet.Spellcasting.Spells[0].Prepared || sheet.Resources[0].Current != 2 || sheet.Defenses["armor-class"].Value != 11 || sheet.Skills["religion"].Value != 1 || len(build.Proficiencies) != 8 || build.Gold != 118 {
		t.Fatalf("build=%+v sheet=%+v", build, sheet)
	}
	for _, tc := range []struct{ concept, background string }{{"Elf Cleric", "Acolyte"}, {"Human Cleric", "Soldier"}, {"Human Wizard", "Acolyte"}, {"Human Cleric", ""}} {
		if _, err := SupportedBuildForConcept(tc.concept, tc.background); err == nil {
			t.Fatalf("accepted %+v", tc)
		}
	}
}

func TestStartingScoreSources(t *testing.T) {
	for _, tc := range []struct {
		class, background string
		hp                int
	}{{"Fighter", "Soldier", 12}, {"Cleric", "Acolyte", 10}} {
		b, err := SupportedBuildForConcept("Human "+tc.class, tc.background)
		if err != nil {
			t.Fatal(err)
		}
		data, err := b.Stats()
		if err != nil {
			t.Fatal(err)
		}
		var envelope map[string]any
		if err = json.Unmarshal(data, &envelope); err != nil {
			t.Fatal(err)
		}
		creation := envelope["srd521_creation"].(map[string]any)
		record := creation["ability_scores"].(map[string]any)
		source := record["source_id"].(string)
		if choice, ok := catalogueRecords(t, "character-backgrounds.json")[backgroundID+"choice/"+strings.ToLower(tc.background)+"/ability-increases"]; !ok || !slices.Contains(choice.OptionKeys, source) {
			t.Fatal("missing catalogue choice")
		}
		if source != backgroundKey+"backgrounds/"+strings.ToLower(tc.background)+"/ability-increases/all-three-1" {
			t.Fatal(source)
		}
		b.Abilities["wisdom"]++
		if _, err = b.Stats(); err == nil {
			t.Fatal("altered score accepted")
		}
		check := func() {
			raw, err := json.Marshal(envelope)
			if err != nil {
				t.Fatal(err)
			}
			sheet, err := Project(raw, 1, tc.hp, tc.hp, 0)
			if err != nil || sheet.StartingScores != "" || sheet.MaxHP.Value != tc.hp {
				t.Fatalf("untrusted or legacy record changed projection: %v", err)
			}
		}
		record["source_id"] = "wrong"
		check()
		record["source_id"] = source
		record["base"].(map[string]any)["strength"] = 20
		check()
		delete(creation, "ability_scores")
		check()
	}
}
