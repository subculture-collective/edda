//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// lands rules who is in the area of a spell and casts it in a fight with these dice.
func (s sceneTable) lands(spell string, slot int, answers game.SceneAnswers, faces ...int) string {
	s.t.Helper()
	cast := castIntent(spell, slot)
	s.must(s.answer(s.shown(cast).SceneForm, answers))
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(s.previewIntent(cast), s.actor), faces...)))
}

// A foe that plants hold away from everybody takes its action to break free, and then
// goes on with its movement.
func TestIntegrationFoesBreakFreeOfAnEntangle(t *testing.T) {
	s := travelTable(t, "druid", srd521.EntangleSpell)
	s.meets("Rex")
	s.against(80, map[string]string{"Bram": "zombie", "Rex": "zombie"})
	got := s.lands(srd521.EntangleSpell, 1, game.SceneAnswers{"inside": {"Bram"}}, 1)
	has(t, got, "Bram: fails the Strength save: it has the Restrained condition until the spell ends or it frees itself")
	told := s.ends(1)
	has(t, told, "Bram takes its action to break free of the plants with a Strength (Athletics) check and fails.")
	if s.feet("Bram") != 80 || s.feet("Rex") != 60 {
		t.Fatalf("Bram is %d feet away and Rex %d", s.feet("Bram"), s.feet("Rex"))
	}
	told = s.ends(20)
	has(t, told, "Bram takes its action and breaks free of the plants with a Strength (Athletics) check.")
	// The plants are Difficult Terrain.
	if s.feet("Bram") != 70 || s.under("Bram", srd521.ConditionRestrained) {
		t.Fatalf("Bram is %d feet away: %+v", s.feet("Bram"), s.actor2(s.names["Bram"]).Instances)
	}
	if told = s.ends(); strings.Contains(told, "breaks free") {
		t.Fatal(told)
	}
}

// Webs catch a foe as its turn starts, and it can use the same turn to get free. One too
// weak for it does something else.
func TestIntegrationFoesBreakFreeOfAWeb(t *testing.T) {
	s := travelTable(t, "wizard", srd521.WebSpell)
	s.against(60, map[string]string{"Bram": "brown-bear"})
	s.lands(srd521.WebSpell, 2, game.SceneAnswers{"inside": {"Bram"}, "anchor": {srd521.WebAnchored}})
	told := s.ends(1, 20)
	has(t, told, "Bram takes its action and breaks free of the webs with a Strength (Athletics) check.")
	if s.feet("Bram") != 40 || s.under("Bram", srd521.ConditionRestrained) {
		t.Fatalf("Bram is %d feet away: %+v", s.feet("Bram"), s.actor2(s.names["Bram"]).Instances)
	}
}

// The tentacles hold a foe that fails its check.
func TestIntegrationFoesBreakFreeOfBlackTentacles(t *testing.T) {
	s := travelTable(t, "wizard", srd521.BlackTentaclesSpell)
	s.against(60, map[string]string{"Bram": "brown-bear"})
	has(t, s.lands(srd521.BlackTentaclesSpell, 4, game.SceneAnswers{"inside": {"Bram"}}, fails(3+1)...), "it has the Restrained condition")
	has(t, s.ends(1, 1, 1, 1, 1), "Bram takes its action to break free of the tentacles with a Strength (Athletics) check and fails.")
	has(t, s.ends(20, 20), "Bram takes its action and breaks free of the tentacles with a Strength (Athletics) check.")
}

// #1091: a Tiny flyer can't come through a Wind Wall and its arrow misses, while a bear
// walks through. The storyteller reads what else the wind does.
func TestIntegrationWindWallStopsSmallFlyers(t *testing.T) {
	s := travelTable(t, "druid", srd521.WindWallSpell)
	s.meets("Rex")
	s.against(60, map[string]string{"Bram": "sprite", "Rex": "brown-bear"})
	s.lands(srd521.WindWallSpell, 3, game.SceneAnswers{"inside": {}, "size_feet": {"50"}, "behind": {"Bram", "Rex"}}, 1, 1, 1, 1)
	s.mustTell("It keeps fog, smoke and other gases out, no flying creature or object that is Small or smaller and nothing in gaseous form can pass through it")
	stood := s.feet("Bram")
	told := s.ends(20, 20)
	has(t, told, "The Wind Wall throws it upward, so it misses.", "The Wind Wall holds Bram back.")
	if s.feet("Bram") != stood || s.feet("Rex") >= 60 {
		t.Fatalf("Bram is %d feet away and Rex %d: %s", s.feet("Bram"), s.feet("Rex"), told)
	}
}
