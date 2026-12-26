//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const (
	dismissal    = srd521.DispelEvilAndGoodSpell + ":" + srd521.CohortDismiss
	enchantment  = srd521.DispelEvilAndGoodSpell + ":" + srd521.CohortBreak
	dispelsAndGo = "Dispel Evil and Good ends"
)

// wards casts Dispel Evil and Good.
func (s sceneTable) wards() {
	s.t.Helper()
	s.refill()
	p := s.previewIntent(castIntent(srd521.DispelEvilAndGoodSpell, 5))
	s.confirm(s.request(p, s.actor), 3)
	if s.concentrationOf() == nil {
		s.t.Fatal("no concentration")
	}
}

// dismisses uses Dismissal on a creature, with this face on its save.
func (s sceneTable) dismisses(name string, faces ...int) string {
	s.t.Helper()
	p := s.previewIntent(castIntent(dismissal, 0))
	if !p.Available || !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == s.names[name] }) {
		s.t.Fatalf("dismissal of %s: %+v", name, p)
	}
	got := receiptAs[srd521.CohortCastReceipt](s.t, s.roll(s.request(p, s.names[name]), faces...))
	if s.concentrationOf() != nil || len(got.Results) != 1 {
		s.t.Fatalf("the spell goes on: %+v", got)
	}
	return got.Results[0].Outcome
}

// Dismissal sends a Celestial, an Elemental, a Fey, a Fiend or an Undead within 5 feet
// away, and ends the spell whatever comes of it (#944).
func TestIntegrationDismissalInAFight(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.hold(srd521.DispelEvilAndGoodSpell)
	s.meets("Bones", "Imp", "Wolf")
	s.refused(castIntent(dismissal, 0), "concentration is required")
	s.against(5, map[string]string{"Bones": "zombie", "Imp": "imp", "Wolf": "wolf"})
	s.healthy("Bones", "Imp", "Wolf")
	s.wards()
	s.does(combat.EncounterEndTurn)
	s.healthy("Bones", "Imp", "Wolf")

	p := s.previewIntent(castIntent(dismissal, 0))
	if !containsCost(p.Costs, "magic-action", 1) || len(p.Targets) != 3 {
		t.Fatalf("preview: %+v", p)
	}
	// A creature of another type seems to succeed.
	has(t, s.dismisses("Wolf"), "succeeds", "it stays where it is", dispelsAndGo)
	s.refused(castIntent(dismissal, 0), "concentration is required")

	again := func() {
		t.Helper()
		s.healthy("Bones", "Imp", "Wolf")
		s.does(combat.EncounterEndTurn)
		s.wards()
		s.healthy("Bones", "Imp", "Wolf")
		s.does(combat.EncounterEndTurn)
	}
	again()
	has(t, s.dismisses("Imp", 20, 2), "succeeds", "it stays where it is", dispelsAndGo)
	again()
	has(t, s.dismisses("Imp", 1, 2), "fails", "it is sent back to its home plane", dispelsAndGo)
	if n := s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive AND location_id IS NULL`, s.names["Imp"]); n != 1 || s.encounter().IsFoe(s.names["Imp"]) {
		t.Fatal("the Imp is still here")
	}
	again()
	has(t, s.dismisses("Bones", 1), "it is sent to the Shadowfell")
	if e := s.encounter(); e == nil || e.Status != "active" || len(e.Foes()) != 1 {
		t.Fatalf("the fight with the Wolf: %+v", e)
	}
}

// Outside a fight the storyteller says who is here, whom a listed creature possesses, and
// who is at home on another plane.
func TestIntegrationDispelEvilOutsideAFight(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	s.hold(srd521.DispelEvilAndGoodSpell)
	s.meets("Bram", "Ghost", "Imp")
	near := game.SceneAnswers{"here": {"Bram", "Ghost", "Imp"}, "distance_feet": {"5"}, s.block("Bram"): {"commoner"}, s.block("Ghost"): {"ghost"}, s.block("Imp"): {"lemure"}}
	s.must(s.answer(s.form(companySubject), near))
	s.wards()

	s.refused(castIntent(enchantment, 0), "The GM says whether such a creature has anyone here in its power")
	held := func(names ...string) *game.SceneForm {
		t.Helper()
		form := s.shown(castIntent(enchantment, 0)).SceneForm
		if form == nil || !form.Needed || len(field(t, form, "held").Options) != 4 {
			t.Fatalf("form: %+v", form)
		}
		s.must(s.answer(form, game.SceneAnswers{"held": names}))
		return form
	}
	held("Bram")
	if form := s.shown(castIntent(enchantment, 0)).SceneForm; form == nil || form.Needed || len(field(t, form, "held").Value) != 0 {
		t.Fatalf("what the GM said is shown: %+v", form)
	}
	p := s.previewIntent(castIntent(enchantment, 0))
	if len(p.Targets) != 1 || p.Targets[0].ID != s.names["Bram"] {
		t.Fatalf("targets: %+v", p.Targets)
	}
	has(t, s.follow(enchantment), "is no longer possessed, Charmed or Frightened by Celestials", dispelsAndGo)
	if s.concentrationOf() != nil {
		t.Fatal("the spell goes on")
	}
	// The answer is used up, and one that names nobody holds only for now.
	s.wards()
	held()
	s.refused(castIntent(enchantment, 0), "No creature within reach is possessed")
	s.later(6)
	s.refused(castIntent(enchantment, 0), "The GM says whether")

	// A Charmed condition that a Fiend left on the caster needs no answer.
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, s.actor, srd521.Conditions{Instances: []srd521.ConditionInstance{
		{ID: "of-the-imp", Condition: srd521.ConditionCharmed, Source: "srd-5.2.1:content/spells/test-source", Creator: s.names["Imp"].String()},
		{ID: "of-bram", Condition: srd521.ConditionCharmed, Source: "srd-5.2.1:content/spells/test-source", Creator: s.names["Bram"].String()},
	}})
	has(t, s.follow(enchantment), "is freed of 1 Charmed or Frightened condition(s)")

	// On the Material Plane a Ghost goes to the Shadowfell.
	s.wards()
	has(t, s.dismisses("Ghost", 1), "it is sent to the Shadowfell", dispelsAndGo)
	if s.offers(srd521.DispelEvilAndGoodSpell+":"+srd521.CohortDismiss, 0, "Ghost") {
		t.Fatal("the Ghost is still here")
	}
	// On another plane the storyteller says who is at home.
	s.exec(`UPDATE locations SET properties=jsonb_set(COALESCE(properties,'{}'),'{srd521_plane}','"the Nine Hells"') WHERE id=(SELECT current_location_id FROM player_characters WHERE id=$1)`, s.actor)
	s.wards()
	s.refused(castIntent(dismissal, 0), "The GM says who here is at home on this plane first")
	form := s.shown(castIntent(dismissal, 0)).SceneForm
	if form == nil || !form.Needed || !strings.Contains(form.Help, "Nine Hells") {
		t.Fatalf("form: %+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"home": {"Imp"}}))
	has(t, s.dismisses("Imp", 1), "fails", "it is on its home plane already", "it stays where it is", dispelsAndGo)
	if n := s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND location_id IS NOT NULL`, s.names["Imp"]); n != 1 {
		t.Fatal("the Imp is gone")
	}
}
