//go:build integration

package handlers_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/jackc/pgx/v5"
)

const phantasmalForce = srd521.PhantasmalForceSpell

// cage is a phantasm that hurts Bram in this way, or not at all.
func cage(harm, does string) game.SceneAnswers {
	return game.SceneAnswers{"who": {"Bram"}, "what": {"A cage of burning bars closes around it"}, "possible": {"yes"}, "harm": {harm}, "does": {does}}
}

// phantasm is the Phantasmal Force that Bram is under in the fight, or nil.
func (s sceneTable) phantasm() *combat.Affliction {
	s.t.Helper()
	return s.encounter().Phantasm(s.names["Bram"])
}

// Outside a fight the storyteller plays the phantasm. It comes along into a fight and
// out of it.
func TestIntegrationPhantasmalForce(t *testing.T) {
	s := travelTable(t, "wizard", phantasmalForce)
	cast := castIntent(phantasmalForce, 2)
	s.here("Wight", 30, "Bram")
	s.refused(cast, "Say whom you deceive and what it perceives")
	form := s.shown(cast).SceneForm
	if form == nil || form.Title != "What the creature perceives" || len(form.Fields) != 6 {
		t.Fatalf("%+v", form)
	}
	no := maps.Clone(cage("", ""))
	delete(no, "harm")
	delete(no, "does")
	no["possible"], no["why"] = []string{"no"}, []string{"The hall is too low for a castle"}
	s.must(s.answer(form, no))
	s.refused(cast, "The storyteller says that can't be done: The hall is too low for a castle.")

	// A success leaves nothing to concentrate on.
	has(t, s.asked(phantasmalForce, 2, cage("harmless", "studies"), 20, "Bram"), "Bram: succeeds on the Intelligence save: no effect")
	if s.concentrationOf() != nil || s.holding() != "" {
		t.Fatalf("after a success: %q, %+v", s.holding(), s.concentrationOf())
	}
	s.refill()
	if told := s.asked(phantasmalForce, 2, cage("harmless", "studies"), 1, "Bram"); !strings.Contains(told, "it takes the phantasm for real while you concentrate") || strings.Contains(told, "damage") {
		t.Fatalf("a harmless one: %s", told)
	}
	s.mustTell("“A cage of burning bars closes around it”. It holds Bram")
	if strings.Contains(s.tells(), "2d8") {
		t.Fatalf("a harmless one: %s", s.tells())
	}

	// A dangerous one hurts at once.
	s.refill()
	before := s.hp(s.names["Bram"])
	s.must(s.answer(s.shown(cast).SceneForm, cage(srd521.PhantasmHunts, "studies")))
	has(t, strings.Join(s.previewIntent(cast).Options, " "), "What it perceives: “A cage of burning bars closes around it”. It deals 2d8 Psychic damage now")
	has(t, s.held(phantasmalForce, 2, 1, "Bram"), "Bram: fails the Intelligence save and takes 16 psychic damage: it takes the phantasm for real", "on each of your turns")
	if got := s.hp(s.names["Bram"]); got != before-16 || s.concentrationOf() == nil || s.holding() != "phantasmal-force Bram" {
		t.Fatalf("%d of %d Hit Points, holding %q", got, before, s.holding())
	}
	s.mustTell("on each of the character's turns it deals 2d8 Psychic damage to the creature")
	s.mustTell("The creature can't get away from it")

	// In a fight it hurts Bram as each of the caster's turns starts.
	s.against(20, map[string]string{"Bram": "wight"})
	a := s.phantasm()
	if a == nil || a.Choice != srd521.PhantasmHunts || a.Order != srd521.PhantasmStudied || a.DC != 17 || s.holding() != "" {
		t.Fatalf("in the fight: %+v, holding %q", a, s.holding())
	}
	s.sturdy("Bram")
	// The Study action: 10 on the die is not enough against DC 17.
	has(t, s.ends(10, 8, 8), "Bram takes a Study action to examine the phantasm, an Intelligence (Investigation) check, and still takes it for real.", "The phantasm hurts Bram for 16 psychic damage as your turn starts.")
	if got := s.encounter().FocusFoe().HP; got != 184 {
		t.Fatalf("%d Hit Points left", got)
	}
	// The spell outlasts the fight.
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Status = "completed"; return nil })
	if s.concentrationOf() == nil {
		t.Fatal("the caster still concentrates")
	}
}

// A creature that examines the phantasm sees through it with a success, and the spell
// is over.
func TestIntegrationPhantasmalForceSeenThrough(t *testing.T) {
	s := travelTable(t, "wizard", phantasmalForce)
	s.here("Wight", 20, "Bram")
	s.against(20, map[string]string{"Bram": "wight"})
	has(t, s.asked(phantasmalForce, 2, cage(srd521.PhantasmHunts, "studies"), 1, "Bram"), "takes 16 psychic damage")
	hp := s.hp(s.names["Bram"])
	told := s.ends(20)
	has(t, told, "Bram takes a Study action to examine the phantasm, an Intelligence (Investigation) check, and knows it for an illusion. Phantasmal Force ends.")
	if strings.Contains(told, "The phantasm hurts") || s.hp(s.names["Bram"]) != hp || s.phantasm() != nil || s.concentrationOf() != nil {
		t.Fatalf("%s: %+v, %+v", told, s.phantasm(), s.concentrationOf())
	}

	// Another one lasts until the caster lets it go.
	s.refill()
	s.asked(phantasmalForce, 2, cage("harmless", "fights"), 1, "Bram")
	if told := s.all(1); strings.Contains(told, "Study action") || strings.Contains(told, "The phantasm hurts") {
		t.Fatalf("it fights on: %s", told)
	}
	s.does(srd521.EndConcentration)
	if s.phantasm() != nil {
		t.Fatalf("%+v", s.phantasm())
	}
	// A creature that saves leaves the caster nothing to concentrate on.
	s.refill()
	s.all(1)
	has(t, s.asked(phantasmalForce, 2, cage("harmless", "fights"), 20, "Bram"), "succeeds")
	if s.concentrationOf() != nil {
		t.Fatalf("%+v", s.concentrationOf())
	}
	// The damage can be the end of the creature, and of the fight.
	s.all(1)
	s.refill()
	s.exec(`UPDATE npcs SET hp=2 WHERE id=$1`, s.names["Bram"])
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Bram"], 2); return nil })
	has(t, s.asked(phantasmalForce, 2, cage(srd521.PhantasmStands, "fights"), 1, "Bram"), "takes 16 psychic damage", "it falls")
	if s.concentrationOf() != nil || s.encounter().Status == "active" {
		t.Fatalf("%+v, %s", s.concentrationOf(), s.encounter().Status)
	}
}

// A creature gets away from a phantasm that stays in its place, unless it can't move.
func TestIntegrationPhantasmalForceLeftBehind(t *testing.T) {
	s := travelTable(t, "bard", phantasmalForce)
	s.here("Brown Bear", 5, "Bram")
	s.against(5, map[string]string{"Bram": "brown-bear"})
	s.sturdy("Bram")
	has(t, s.asked(phantasmalForce, 2, cage(srd521.PhantasmStands, "fights"), 1, "Bram"), "takes 16 psychic damage", "until it gets away from it")

	// Restrained, the bear stays where the flames are.
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		actor := e.FocusFoe()
		actor.Instances = append(actor.Instances, srd521.ConditionInstance{ID: "held", Condition: srd521.ConditionRestrained, Source: "srd-5.2.1:test"})
		return nil
	})
	has(t, s.all(1), "The phantasm hurts Bram for 16 psychic damage")
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		actor := e.FocusFoe()
		actor.Instances = slices.DeleteFunc(actor.Instances, func(c srd521.ConditionInstance) bool { return c.ID == "held" })
		return nil
	})
	hp := s.hp(s.names["Bram"])
	told := s.all(1)
	has(t, told, "Bram gets away from the phantasm, which hurts it no longer.")
	if a := s.phantasm(); a == nil || a.Choice != "" || s.feet("Bram") != 5 || s.hp(s.names["Bram"]) != hp || strings.Contains(told, "The phantasm hurts") {
		t.Fatalf("%+v at %d feet: %s", a, s.feet("Bram"), told)
	}
	if told := s.all(1); strings.Contains(told, "phantasm") {
		t.Fatalf("on the next turn: %s", told)
	}
	// The story ends it once the fight is over.
	if _, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Phantasmal Force", Reason: "it sees through it"}); err == nil {
		t.Fatal("the fight's own rules decide")
	}
}
