//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
)

func prison(kind string) string { return srd521.ImprisonmentSpell + ":" + kind }

// A prison under the ground takes a creature out of the scene until the
// storyteller says that what ends the spell has happened.
func TestIntegrationImprisonmentTakesACreatureAway(t *testing.T) {
	s := heldTable(t, "wizard", "Wight", []string{srd521.ImprisonmentSpell, srd521.CharmMonsterSpell}, []string{"Bones", "Rattle"})
	s.emptyHands()
	burial := prison(srd521.PrisonBurial)
	terms := game.SceneAnswers{"who": {"Bones"}, "what": {"Someone lays a white rose on the grave of Queen Isolde"}, "possible": {"yes"}}
	form := s.shown(castIntent(burial, 9)).SceneForm
	if form == nil {
		t.Fatalf("asks nothing: %+v", s.shown(castIntent(burial, 9)))
	}
	no := game.SceneAnswers{"who": {"Bones"}, "what": {"The sun goes out"}, "possible": {"no"}, "why": {"Not in ten years"}}
	s.must(s.answer(form, no))
	s.refused(castIntent(burial, 9), "The storyteller says that can't be done: Not in ten years.")
	s.must(s.answer(s.shown(castIntent(burial, 9)).SceneForm, terms))
	s.refused(castIntent(burial, 9), "needs a statuette of the creature")
	s.component(srd521.StatuetteID, srd521.StatuetteMinGP)

	// A success keeps the spell away for a day.
	has(t, s.held(burial, 9, 20, "Bones"), "Bones: succeeds", "can't affect it for the next 24 hours")
	s.refill()
	s.must(s.answer(s.shown(castIntent(burial, 9)).SceneForm, terms))
	s.refused(castIntent(burial, 9), "Bones saved against Imprisonment. The spell can't affect it for another")
	s.passes(24 * 3600)
	s.refill()
	has(t, s.held(burial, 9, 1, "Bones"), "Bones: fails", "entombed beneath the earth")
	if got := s.holding(); got != "imprisonment Bones" {
		t.Fatalf("holding %q", got)
	}
	s.mustTell("“Someone lays a white rose on the grave of Queen Isolde”")
	s.mustTell("It holds Bones")
	if got := s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND quantity=1 AND properties->>'srd521_id'=$2`, s.actor, srd521.StatuetteID); got != 1 {
		t.Fatalf("%d statuettes", got)
	}

	// Nobody reaches it, and it joins no fight.
	s.refill()
	if s.offers(srd521.CharmMonsterSpell, 4, "Bones") || !s.offers(srd521.CharmMonsterSpell, 4, "Rattle") {
		t.Fatal("a buried creature can be charmed")
	}
	story := game.NewStoryService(testPool)
	foe := tools.PlannedFoe{NPCID: s.names["Bones"], Name: "Bones", StatBlock: "wight"}
	if _, err := story.StageFight(t.Context(), s.campaign, s.actor, tools.FightPlan{Foes: []tools.PlannedFoe{foe}, DistanceFeet: 20, Light: "bright"}); err == nil || !strings.Contains(err.Error(), "is imprisoned") {
		t.Fatalf("staged: %v", err)
	}
	s.passes(400 * 24 * 3600)
	if got := s.holding(); got != "imprisonment Bones" {
		t.Fatalf("after a year: %q", got)
	}
	_, err := story.EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Imprisonment", Reason: "A pilgrim leaves a white rose"})
	s.must(err)
	if s.holding() != "" {
		t.Fatalf("holding %q", s.holding())
	}
	s.refill()
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bones", "Rattle"}, "distance_feet": {"20"}, s.block("Bones"): {"Wight"}, s.block("Rattle"): {"Wight"}}))
	if !s.offers(srd521.CharmMonsterSpell, 4, "Bones") {
		t.Fatal("Bones doesn't come back")
	}
}

// Chains and slumber leave the creature in the scene, and a fight finds it
// Restrained or Unconscious there.
func TestIntegrationImprisonmentInAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Wight", []string{srd521.ImprisonmentSpell}, []string{"Bones"})
	s.emptyHands()
	s.component(srd521.StatuetteID, srd521.StatuetteMinGP)
	terms := game.SceneAnswers{"who": {"Bones"}, "what": {"The bell of Hallow Hill rings"}, "possible": {"yes"}}
	has(t, s.asked(prison(srd521.PrisonSlumber), 9, terms, 1, "Bones"), "Unconscious and can't be awoken")
	s.joins("Bones", "wight")
	s.fight(s.names["Bones"])
	foe := s.encounter().FocusFoe()
	if !foe.Has(srd521.ConditionUnconscious) || s.holding() != "" {
		t.Fatalf("%+v, holding %q", foe.Instances, s.holding())
	}
	s.does(combat.EncounterEndTurn)
	if !s.encounter().FocusFoe().Has(srd521.ConditionUnconscious) {
		t.Fatalf("it woke up: %+v", s.encounter().FocusFoe())
	}
	s.does(combat.EncounterStandDown)
	if m := s.storyMagic(); s.holding() != "imprisonment Bones" || m[0].Until != 0 || m[0].Choice != srd521.PrisonSlumber || m[0].What != terms["what"][0] {
		t.Fatalf("after the fight: %q %+v", s.holding(), m)
	}

	// The next casting on it takes the place of this one.
	s.refill()
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bones"}, "distance_feet": {"20"}, s.block("Bones"): {"Wight"}}))
	has(t, s.asked(prison(srd521.PrisonChains), 9, terms, 1, "Bones"), "Restrained by chains")
	if m := s.storyMagic(); len(m) != 1 || m[0].Choice != srd521.PrisonChains {
		t.Fatalf("%+v", m)
	}
	s.joins("Bones", "wight")
	s.fight(s.names["Bones"])
	if foe := s.encounter().FocusFoe(); !foe.Has(srd521.ConditionRestrained) || foe.Has(srd521.ConditionUnconscious) {
		t.Fatalf("%+v", foe.Instances)
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterStandDown}, "Somebody still fights you.")
}
