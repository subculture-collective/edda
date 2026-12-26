//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// In a fight the storyteller says whom the terrain of a Mirage Arcane slows, and whom it
// cuts off (#1917).
func TestIntegrationMirageArcaneInAFight(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.MirageArcaneSpell)
	s.trip(srd521.MirageArcaneSpell, 7, words("The meadow is a marsh with a crevasse"))
	terrain := srd521.MirageArcaneSpell + ":" + srd521.StoryTerrain
	s.refused(castIntent(terrain, 0), "Outside a fight the storyteller says")
	if s.lists(terrain) {
		t.Fatal("offered outside a fight")
	}

	s.meets("Bones", "Tam")
	s.against(60, map[string]string{"Bones": "zombie", "Tam": "zombie"})
	s.healthy("Bones", "Tam")
	if !s.lists(terrain) {
		t.Fatal("not offered in a fight")
	}
	s.refused(castIntent(terrain, 0), "Ask the storyteller whom the terrain of your Mirage Arcane slows or stops")
	form := func() *game.SceneForm {
		t.Helper()
		f := s.shown(castIntent(terrain, 0)).SceneForm
		if f == nil || !strings.Contains(f.Help, "“The meadow is a marsh with a crevasse”") {
			t.Fatalf("form: %+v", f)
		}
		return f
	}
	s.mustRefuse(form(), game.SceneAnswers{"rough": {"me"}, "even": {"me"}}, "not both")
	s.mustRefuse(form(), game.SceneAnswers{"beyond": {"me", "Bones", "Tam"}}, "only the creatures on one side")
	s.must(s.answer(form(), game.SceneAnswers{"rough": {"me"}}))
	has(t, s.ruled(), "The GM ruled on the terrain of your Mirage Arcane. Difficult Terrain slows "+s.name())
	p := s.previewIntent(castIntent(terrain, 0))
	has(t, strings.Join(p.Options, " "), "Difficult Terrain slows "+s.name(), "It takes no action.")
	has(t, s.follow(terrain), "Difficult Terrain slows "+s.name())
	left := s.encounter().Budget.Movement
	step := s.previewIntent(game.ActionIntent{Kind: combat.EncounterRetreat})
	has(t, strings.Join(step.Options, " "), "Difficult Terrain: this 5-foot step costs 10 feet of movement in total.")
	s.steps(combat.EncounterRetreat, 1)
	if e := s.encounter(); e.Budget.Movement != left-10 || !e.Budget.Action || !e.Budget.BonusAction {
		t.Fatalf("budget %+v", e.Budget)
	}

	// What was said stays in the form, and one answer takes the place of another.
	f := form()
	if got := field(t, f, "rough").Value; len(got) != 1 || got[0] != s.actor.String() {
		t.Fatalf("rough now: %v", got)
	}
	s.must(s.answer(f, game.SceneAnswers{"beyond": {"Bones"}}))
	has(t, s.follow(terrain), "Something that nobody can cross on foot is between Bones and everybody else.")
	if e := s.encounter(); e.Mirage == nil || e.Difficult(s.actor) {
		t.Fatalf("terrain: %+v", e.Mirage)
	}
	bones, tam := s.feet("Bones"), s.feet("Tam")
	told := s.does(combat.EncounterEndTurn)
	has(t, told, "The Mirage Arcane holds Bones back.")
	if s.feet("Bones") != bones || s.feet("Tam") >= tam {
		t.Fatalf("Bones %d to %d, Tam %d to %d: %s", bones, s.feet("Bones"), tam, s.feet("Tam"), told)
	}

	// Once the spell is over, so is what it did.
	p = s.previewIntent(castIntent(srd521.MirageArcaneSpell+":"+srd521.StoryEnd, 0))
	has(t, s.confirm(s.request(p, p.Targets[0].ID), 3).Narrative, "the ground is what it really is")
	if s.encounter().Mirage != nil || s.lists(terrain) {
		t.Fatalf("still there: %+v", s.encounter().Mirage)
	}
	s.does(combat.EncounterEndTurn)
	if s.feet("Bones") >= bones {
		t.Fatalf("Bones stays %d feet away", s.feet("Bones"))
	}
}
