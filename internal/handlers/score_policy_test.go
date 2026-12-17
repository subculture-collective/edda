package handlers_test

import (
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/world"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
)

// Public payloads cannot promote a method or submit their own dice. Unknown
// keys leave the two previously supported builds on their fixed defaults.
func TestPublicProfileCannotGrantScorePolicy(t *testing.T) {
	for _, tc := range []struct {
		class, background string
		hp                int
	}{
		{"Fighter", "Soldier", 12}, {"Cleric", "Acolyte", 10},
	} {
		raw, err := json.Marshal(map[string]any{
			"score_policy": map[string]bool{"random": true, "point_cost": true},
			"character_profile": map[string]any{
				"name": "Mira", "concept": "Human " + tc.class, "background": tc.background,
				"rules_choices": map[string]any{"origin": "Human", "class": tc.class, "background": tc.background,
					"method": "random", "rolls": []int{6, 6, 6, 6}, "score_policy": map[string]bool{"random": true}},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		var req api.WorldBuildRequest
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Fatal(err)
		}
		b, err := world.ValidateRulesCharacter(req.CharacterProfile)
		if err != nil {
			t.Fatal(err)
		}
		stats, err := b.Stats()
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := srd521.Project(stats, 1, tc.hp, tc.hp, 0)
		if err != nil || len(sheet.CreationChoices) != 0 || len(srd521.PrivateOriginResults(stats)) != 0 || sheet.StartingScores == "" {
			t.Fatalf("%s: public policy injection or lost default: %v", tc.class, err)
		}
	}
}
