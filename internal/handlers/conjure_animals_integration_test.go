//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	conjureAnimals = srd521.ConjureAnimalsSpell
	packGoesAlong  = conjureAnimals + ":" + srd521.PackMove
)

// byPack reports whether the caster stands beside the live pack, as the game sees it.
func (s sceneTable) byPack() bool {
	s.t.Helper()
	now, err := game.ReadSpellClock(s.t.Context(), testPool, s.campaign)
	s.must(err)
	cast, err := game.PackStrengthCast(s.t.Context(), testPool, s.campaign, s.actor, now, nil)
	s.must(err)
	if cast != "" && cast != s.concentrationOf().ID {
		s.t.Fatalf("the pack of another cast: %s", cast)
	}
	return cast != ""
}

// The pack tears at whoever it comes near and whoever ends a turn there. It goes along
// when its caster moves, once a turn.
func TestIntegrationConjureAnimalsInAFight(t *testing.T) {
	s := travelTable(t, "druid", conjureAnimals)
	s.meets("Rex")
	s.against(20, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
	s.sturdy("Bram", "Rex")
	form := s.shown(castIntent(conjureAnimals, 4)).SceneForm
	if form == nil || form.Title != "Where the spectral pack appears" || len(form.Fields) != 2 || form.Fields[0].Player || form.Fields[1].Player ||
		slices.ContainsFunc(form.Fields[0].Options, func(o game.SceneOption) bool { return o.ID == s.actor.String() }) {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Bram"}, "beside": {"yes"}}))
	p := s.previewIntent(castIntent(conjureAnimals, 4))
	if !p.Available || len(p.Targets) != 1 {
		t.Fatalf("%+v", p)
	}
	told := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID))))
	has(t, told, "a Large pack of spectral animals appears", "4d10 Slashing damage on a failure; ruled that near: Bram")
	if s.hp(s.names["Bram"]) != 200 || s.inZone() != "Bram" || !s.byPack() {
		t.Fatalf("Bram %d; near it %s; beside it %v", s.hp(s.names["Bram"]), s.inZone(), s.byPack())
	}
	s.refused(castIntent(packGoesAlong, 0), "You can move the pack when you move on your turn: move first.")

	// The caster steps away, so nothing says that they still stand beside it.
	s.step(combat.EncounterMove)
	if s.byPack() {
		t.Fatal("still beside the pack")
	}
	s.refused(castIntent(packGoesAlong, 0), "The GM has to say who is near the pack once it has moved.")
	form = s.shown(castIntent(packGoesAlong, 0)).SceneForm
	if form == nil || form.Title != "Who is near the spectral pack once it moves" {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Rex", "Bram"}, "beside": {"yes"}}))
	if s.byPack() {
		t.Fatal("beside the pack before it moved")
	}
	p = s.previewIntent(castIntent(packGoesAlong, 0))
	if !p.Available || s.costs(p) != "" {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "Within 10 feet of the pack then: ", "It comes near Rex, and each saves at once.")
	has(t, s.goes(packGoesAlong, "", 4, 5, 6, 7, 1), "the pack moves up to 30 feet; within 10 feet of it now: ", "Rex: fails the Dexterity save: takes 22 slashing damage")
	if s.hp(s.names["Rex"]) != 178 || s.hp(s.names["Bram"]) != 200 || !s.byPack() {
		t.Fatalf("Rex %d, Bram %d; beside it %v", s.hp(s.names["Rex"]), s.hp(s.names["Bram"]), s.byPack())
	}
	s.refused(castIntent(packGoesAlong, 0), "You can move the pack only once on each of your turns.")
	has(t, s.passesTurn(), "Bram fails the Dexterity save against Conjure Animals (turn-end).", "Rex fails the Dexterity save against Conjure Animals (turn-end).")
}

// Whoever stands within 5 feet of the pack has Advantage on Strength saves, and on nothing
// else, until they move. That others move makes no difference.
func TestIntegrationConjureAnimalsLendsStrength(t *testing.T) {
	s := travelTable(t, "druid", conjureAnimals)
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bram"}, "distance_feet": {"40"}, s.block("Bram"): {"Brown Bear"}}))
	form := s.shown(castIntent(conjureAnimals, 3)).SceneForm
	s.mustRefuse(form, game.SceneAnswers{"inside": {"Bram"}, "beside": {"yes"}}, "you can't be within 5 feet of the pack")
	s.trip(conjureAnimals, 3, game.SceneAnswers{"inside": {}, "beside": {"yes"}})
	if c := s.concentrationOf(); c == nil || c.ExpiresAt-c.StartedAt != 600 {
		t.Fatalf("%+v", c)
	}
	lends := func(kind, ability string) bool {
		t.Helper()
		p := s.previewIntent(game.ActionIntent{Kind: kind, Ability: ability})
		if !p.Available {
			t.Fatalf("%+v", p)
		}
		return strings.Contains(strings.Join(p.Options, " "), "Conjure Animals: Advantage")
	}
	if !lends(srd521.SavingThrow, "strength") || lends(srd521.SavingThrow, "dexterity") || lends(srd521.AbilityCheck, "strength") {
		t.Fatal("the pack lends Advantage on Strength saves only")
	}
	save := receiptAs[srd521.CheckReceipt](t, s.roll(s.request(s.previewIntent(game.ActionIntent{Kind: srd521.SavingThrow, Ability: "strength"}), s.actor), 3, 17))
	if len(save.Dice) != 2 || !slices.Contains(save.AdvantageFrom, srd521.ConjureAnimalsAdvantage) || !slices.Contains(save.SourceIDs, srd521.ConjureAnimalsSource) {
		t.Fatalf("%+v", save)
	}
	s.declare(`{"id":"pack-resistance","ability":"strength","dc":15,"dc_known":true,"on_success":"half","damage_type":"bludgeoning","dice_count":1,"die_sides":6}`)
	hit := receiptAs[srd521.SaveDamageReceipt](t, s.roll(s.request(s.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "pack-resistance"}), uuid.Nil), 6, 3, 15, 15))
	if hit.Check == nil || len(hit.Check.Dice) != 2 || !slices.Contains(hit.Check.AdvantageFrom, srd521.ConjureAnimalsAdvantage) {
		t.Fatalf("%+v", hit)
	}

	live := game.SceneSubject{Spell: conjureAnimals}
	s.must(s.answer(s.form(live), game.SceneAnswers{"inside": {"Bram"}, "beside": {"no"}}))
	if lends(srd521.SavingThrow, "strength") {
		t.Fatal("the caster has left the pack")
	}
	// Outside a fight the pack goes along whenever its caster wants, and whoever it comes
	// near saves at once.
	s.must(s.answer(s.form(live), game.SceneAnswers{"inside": {}, "beside": {"yes"}}))
	bram := s.hp(s.names["Bram"])
	has(t, outcomes(s.trip(packGoesAlong, 0, game.SceneAnswers{"inside": {"Bram"}, "beside": {"no"}}, 2, 3, 4, 1)), "Bram: fails the Dexterity save: takes 9 slashing damage")
	if s.hp(s.names["Bram"]) != bram-9 || s.byPack() {
		t.Fatalf("Bram has %d of %d; beside it %v", s.hp(s.names["Bram"]), bram, s.byPack())
	}

	s.must(s.answer(s.form(live), game.SceneAnswers{"inside": {}, "beside": {"yes"}}))
	s.against(40, map[string]string{"Bram": "brown-bear"})
	s.sturdy("Bram")
	s.step(combat.EncounterDodge)
	if !s.byPack() {
		t.Fatal("the fight moved the caster")
	}
	s.passesTurn()
	if s.feet("Bram") == 40 || !s.byPack() {
		t.Fatalf("Bram is %d feet away; beside the pack %v", s.feet("Bram"), s.byPack())
	}
	s.step(combat.EncounterMove)
	if s.byPack() {
		t.Fatal("the caster moved")
	}
	s.must(s.answer(s.form(live), game.SceneAnswers{"inside": {}, "beside": {"yes"}}))
	if !s.byPack() {
		t.Fatal("the storyteller says they are beside it again")
	}
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if s.byPack() {
		t.Fatal("the pack outlived its Concentration")
	}
}
