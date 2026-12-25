//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	heatObject = srd521.HeatMetalSpell + ":" + srd521.HeatObject
	heatAgain  = srd521.HeatMetalSpell + ":" + srd521.CohortRepeat
)

// Heat Metal heats an object that several creatures touch: who can let go saves, who can't
// has Disadvantage, and a later turn's Bonus Action burns whoever still touches it (#2349).
func TestIntegrationHeatMetalObjectInAFight(t *testing.T) {
	s := travelTable(t, "druid", srd521.HeatMetalSpell)
	s.meets("Rex", "Ulf")
	s.against(30, map[string]string{"Bram": "skeleton", "Rex": "zombie", "Ulf": "zombie"})
	s.healthy("Bram", "Rex", "Ulf")
	seared := func(name string) bool { return s.encounter().Seared(s.names[name]) }
	s.refused(castIntent(heatObject, 3), "Say which metal object you heat")

	form := s.shown(castIntent(heatObject, 3)).SceneForm
	s.mustRefuse(form, game.SceneAnswers{"what": {"the iron chain"}, "possible": {"yes"}, "touching": {"Bram"}, "held": {"Bram"}, "worn": {"Bram"}}, "either can let go of the object or it can't")
	told := outcomes(s.trip(heatObject, 3, game.SceneAnswers{"what": {"the iron chain"}, "possible": {"yes"}, "touching": {"Bram", "Rex", "Ulf"}, "held": {"Bram"}, "worn": {"Rex"}}, 4, 4, 4, 1))
	has(t, told, "“the iron chain”: glows red-hot: 12 Fire damage to whoever is in contact with it", "Bram: takes 12 fire damage; it fails the Constitution save and drops it", "Rex: takes 12 fire damage; it can't get rid of it: Disadvantage on its attack rolls and ability checks until the start of your next turn", "Ulf: takes 12 fire damage")
	if s.hurt("Bram") != 12 || s.hurt("Rex") != 12 || s.hurt("Ulf") != 12 || seared("Bram") || !seared("Rex") || seared("Ulf") {
		t.Fatalf("%s", told)
	}
	s.refused(castIntent(heatAgain, 0), "later turn")

	// The dice keep the level of the cast, and Bram has let go.
	s.healthy("Bram", "Rex", "Ulf")
	s.all(1)
	if seared("Rex") {
		t.Fatal("Rex has Disadvantage past the start of the caster's turn")
	}
	if p := s.shown(castIntent(heatAgain, 0)); !p.Available || p.SceneForm == nil || p.SceneForm.Needed || !slices.ContainsFunc(p.Options, func(o string) bool {
		return strings.HasPrefix(o, "“the iron chain” glows red-hot: 3d8 Fire damage")
	}) {
		t.Fatalf("%+v %+v", p, p.SceneForm)
	}
	receipt := s.trip(heatAgain, 0, nil, 2, 2, 2)
	told = outcomes(receipt)
	has(t, told, "Rex: takes 6 fire damage", "Ulf: takes 6 fire damage")
	if budget := s.encounter().Budget; strings.Contains(told, "Bram") || receipt.SlotsBefore != receipt.SlotsAfter || budget.BonusAction || !budget.Action {
		t.Fatalf("%s %+v", told, budget)
	}
	s.refused(castIntent(heatAgain, 0), "")

	// The caster takes the chain up, burns, keeps hold and has Disadvantage.
	s.healthy("Bram", "Rex", "Ulf")
	s.all(1)
	sling := s.wields("sling", "Sling")
	s.ammunition("bullets-sling", "Sling bullets", 20)
	told = outcomes(s.trip(heatAgain, 0, game.SceneAnswers{"possible": {"yes"}, "touching": {"me"}, "held": {"me"}, "worn": {}}, 1, 1, 1, 20, 20))
	has(t, told, "New Druid: takes 3 fire damage", "it succeeds on the Constitution save and keeps hold: Disadvantage")
	if strings.Contains(told, "Rex") || !s.encounter().Seared(s.actor) {
		t.Fatal(told)
	}
	s.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
		_, err := engine.ApplyConditionInstance(t.Context(), tx, s.campaign, s.actor, e, srd521.Iced("ice", 30), lowDice{})
		return err
	})
	escape := game.ActionIntent{Kind: combat.EncounterEscape, Skill: "athletics"}
	for _, intent := range []game.ActionIntent{attackIntent(sling), escape} {
		if p := s.previewIntent(intent); !p.Available || !strings.Contains(strings.Join(p.Options, " "), srd521.SearedDisadvantage) {
			t.Fatalf("%+v: %+v", intent, p)
		}
	}
	check := receiptAs[engine.EscapeReceipt](t, s.roll(s.request(s.previewIntent(escape), uuid.Nil), 18, 3)).Check
	if check.Mode != "disadvantage" || !slices.Contains(check.DisadvantageFrom, srd521.SearedDisadvantage) {
		t.Fatalf("%+v", check)
	}
}

// Outside a fight each later use is a turn of the campaign's clock, and the storyteller says
// whether the object is still in range and who touches it.
func TestIntegrationHeatMetalObjectOutsideAFight(t *testing.T) {
	s := travelTable(t, "druid", srd521.HeatMetalSpell)
	s.near(20, "Ash", "Bram")
	form := s.shown(castIntent(heatObject, 2)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"what": {"the wooden door"}, "possible": {"no"}, "why": {"it is made of wood"}}))
	s.refused(castIntent(heatObject, 2), "The storyteller says that can't be done: it is made of wood.")

	told := outcomes(s.trip(heatObject, 2, game.SceneAnswers{"what": {"Ash's breastplate"}, "possible": {"yes"}, "touching": {"Ash"}, "worn": {"Ash"}}, 3, 4))
	has(t, told, "Ash: takes 7 fire damage; it can't get rid of it")
	if s.characterHP("Ash") != 33 {
		t.Fatalf("Ash has %d HP", s.characterHP("Ash"))
	}
	clock := s.clock()
	has(t, outcomes(s.trip(heatAgain, 0, nil, 1, 1)), "Ash: takes 2 fire damage")
	if s.characterHP("Ash") != 31 || s.clock() != clock+srd521.NextTurnSeconds {
		t.Fatalf("Ash has %d HP, and %d seconds passed", s.characterHP("Ash"), s.clock()-clock)
	}
	again := func(values game.SceneAnswers) {
		t.Helper()
		s.must(s.answer(s.shown(castIntent(heatAgain, 0)).SceneForm, values))
	}
	again(game.SceneAnswers{"possible": {"no"}})
	s.refused(castIntent(heatAgain, 0), "“Ash's breastplate” is more than 60 feet away from you.")
	again(game.SceneAnswers{"possible": {"yes"}, "touching": {}, "held": {}, "worn": {}})
	s.refused(castIntent(heatAgain, 0), "Nobody touches “Ash's breastplate” now, as far as the storyteller has said.")
	again(game.SceneAnswers{"possible": {"yes"}, "touching": {"Bram"}, "held": {"Bram"}, "worn": {}})
	has(t, outcomes(s.trip(heatAgain, 0, nil, 1, 1, 1)), "Bram: takes 2 fire damage; it fails the Constitution save and drops it")
	s.refused(castIntent(heatAgain, 0), "Nobody touches")
	again(game.SceneAnswers{"possible": {"yes"}, "touching": {"Ash"}, "held": {}, "worn": {"Ash"}})
	// The minute has nine turns after the one of the cast.
	for range 7 {
		has(t, outcomes(s.trip(heatAgain, 0, nil, 1, 1)), "Ash: takes 2 fire damage")
	}
	s.refused(castIntent(heatAgain, 0), "Heat Metal has no turn left.")
}

// The caster can burn itself out of its own Concentration.
func TestIntegrationHeatMetalObjectBurnsItsCaster(t *testing.T) {
	s := travelTable(t, "druid", srd521.HeatMetalSpell)
	s.against(30, map[string]string{"Bram": "zombie"})
	s.healthy("Bram")
	told := outcomes(s.trip(heatObject, 2, game.SceneAnswers{"what": {"the brazier"}, "possible": {"yes"}, "touching": {"me", "Bram"}}, 5, 5, 1))
	has(t, told, "Bram: takes 10 fire damage", "New Druid: takes 10 fire damage", "Heat Metal: ends at once: you lose your Concentration")
	if got := s.concentrationOf(); got != nil {
		t.Fatalf("still concentrating: %+v", got)
	}
	s.refused(castIntent(heatAgain, 0), "Heat Metal concentration is required.")
}
