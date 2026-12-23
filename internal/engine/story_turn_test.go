package engine

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
)

func TestNamesCreature(t *testing.T) {
	for _, tc := range []struct {
		text, name string
		want       bool
	}{
		{"Mirela Voss bows.", "Mirela Voss", true},
		{"“Sit,” says Mirela.", "Mirela Voss", true},
		{"The practice foe waits.", "Practice foe", true},
		{"A fresh foe arrives.", "Practice foe", false},
		{"You practice all day.", "Practice foe", false},
		{"Miles away, a bell rings.", "Mile", false},
		{"Bo laughs.", "Bo", true},
		{"The Old road bends.", "Old Bramwell", false},
		{"Éloïse's lamp is lit.", "Éloïse", true},
		{"Nobody is here.", "", false},
	} {
		if got := namesCreature(tc.text, tc.name); got != tc.want {
			t.Errorf("namesCreature(%q, %q) = %v", tc.text, tc.name, got)
		}
	}
}

func TestCloseAskedCheck(t *testing.T) {
	record := func(asked *game.AskedCheck) string {
		t.Helper()
		calls, err := closeAskedCheck(&TurnContext{State: &game.GameState{AskedCheck: asked}, Applied: []AppliedToolCall{{Tool: "establish_fact"}}})
		if err != nil {
			t.Fatal(err)
		}
		if asked == nil {
			if len(calls) != 1 {
				t.Fatalf("calls: %+v", calls)
			}
			return ""
		}
		if len(calls) != 2 || calls[1].Tool != domain.AskedCheckTool || !json.Valid(calls[1].Result) {
			t.Fatalf("calls: %+v", calls)
		}
		return string(calls[1].Result)
	}
	record(nil)
	asked := game.AskedCheck{Turn: 4, Kind: "ability-check", Ability: "wisdom", Skill: "insight", DC: 23}
	if got := record(&asked); strings.Contains(got, "23") || strings.Contains(got, "success") || !strings.Contains(got, `"rolled":false`) {
		t.Errorf("unrolled: %s", got)
	}
	asked.Rolled, asked.Total = true, 9
	if got := record(&asked); strings.Contains(got, "23") || !strings.Contains(got, `"success":false`) || !strings.Contains(got, `"total":9`) {
		t.Errorf("failed: %s", got)
	}
}

func TestStoryToolFilter(t *testing.T) {
	filter := NewPhaseToolFilter(testRegistry())
	offered := func(version domain.RulesVersion) map[string]bool {
		state := &game.GameState{Campaign: domain.Campaign{RulesVersion: version}}
		names := map[string]bool{}
		for _, tool := range filter.Filter(state, append(testRegistry().List(), llm.Tool{Name: tools.RequestCheckToolName})) {
			names[tool.Name] = true
		}
		return names
	}
	srd := offered(domain.RulesVersionSRD521)
	for name, want := range map[string]bool{tools.RequestCheckToolName: true, "move_player": true, "create_npc": true, "skill_check": false, "roll_dice": false, "update_player_hp": false, "add_item": false, "initiate_combat": false} {
		if srd[name] != want {
			t.Errorf("SRD storyteller offered %s = %v", name, srd[name])
		}
	}
	if legacy := offered(domain.RulesVersionLegacy); legacy[tools.RequestCheckToolName] || !legacy["skill_check"] {
		t.Error("a legacy storyteller lost its own checks or got request_check")
	}
}
