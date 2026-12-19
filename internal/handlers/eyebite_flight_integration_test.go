//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationEyebiteFlight(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		from, firstStep, lastStep   int
		visible, safest, end, react bool
	}{
		{"immediate at 60", 55, 60, 60, false, true, true, false},
		{"59 and occluded", 54, 59, 59, false, true, false, false},
		{"60 and visible", 55, 60, 60, true, true, false, false},
		{"unsafe route", 55, 60, 55, false, false, false, false},
		{"no move out of sight", 60, 0, 60, false, true, false, false},
		{"resume after Reaction", 5, 10, 60, false, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSorcererChoiceTable(t, 11, map[string]any{}, srd521.EyebiteSpell)
			var steps []string
			for distance := tc.firstStep; distance != 0 && distance <= max(tc.firstStep, tc.lastStep); distance += 5 {
				steps = append(steps, fmt.Sprintf(`{"distance_feet":%d,"line_of_sight":%t,"cover":"none"}`, distance, tc.visible || distance < tc.lastStep))
			}
			if tc.end {
				// An available step beyond the exit must not be taken after release.
				steps = append(steps, fmt.Sprintf(`{"distance_feet":%d,"line_of_sight":false,"cover":"none"}`, tc.lastStep+5))
			}
			f.facts(fmt.Sprintf(`"distance_feet":%d,"line_of_sight":true,"cover":"none","eyebite_flight_route":{"safest":%t,"shortest":true,"steps":[%s]}`, tc.from, tc.safest, strings.Join(steps, ",")))
			f.spellRuled(f.target)
			f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}',to_jsonb($2::int)) WHERE id=$1`, f.target, tc.from)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			f.roll(f.request(f.cast("eyebite:panicked", 6), f.target), 3)
			if e := f.encounter(); e.FoeDistance() != tc.from || !f.foe().Has(srd521.ConditionFrightened) {
				t.Fatalf("cast moved or failed to frighten the target: %+v", e.Space)
			}
			if tc.firstStep == 0 {
				// A changed line of sight at the same position isn't movement.
				f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,line_of_sight}','false') WHERE id=$1`, f.target)
			}
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn})
			if !p.Available || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("turn preview: %+v", p)
			}
			req := f.request(p, uuid.Nil)
			if tc.end && !tc.react {
				f.rollsBack(req, nil, actionStages[1:]...)
			}
			req, result := f.races(req)
			f.replays(req, result)
			if !strings.Contains(result.Narrative, "takes the Dash action under Eyebite") {
				t.Fatal(result.Narrative)
			}
			if tc.react {
				if e := f.encounter(); e.Reaction.Pending == nil || e.FoeDistance() != tc.from || e.Budget.Action {
					t.Fatalf("wrong pending flight: %+v", e.Reaction.Pending)
				}
				f.act(combat.EncounterDecline, "", uuid.Nil)
			}
			if e := f.encounter(); e.FoeDistance() != tc.lastStep || f.foe().Has(srd521.ConditionFrightened) == tc.end {
				t.Fatalf("flight ended=%v, distance=%d; want ended=%v, distance=%d", !f.foe().Has(srd521.ConditionFrightened), e.FoeDistance(), tc.end, tc.lastStep)
			}
			if c := f.savedBuild().Casting.Concentration; c == nil || c.Spell != srd521.EyebiteSpell {
				t.Fatalf("flight ended the whole casting: %+v", c)
			}
			if !tc.end {
				if turn := f.endTurn(); !strings.Contains(turn.Narrative, "takes the Dash action under Eyebite") || f.encounter().FoeDistance() != tc.lastStep || !f.foe().Has(srd521.ConditionFrightened) {
					t.Fatalf("panicked creature did not Dash again or invented another step: %s", turn.Narrative)
				}
			}
		})
	}
}
