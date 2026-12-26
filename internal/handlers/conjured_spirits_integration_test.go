//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	conjureFey      = srd521.ConjureFeySpell
	feyAgain        = conjureFey + ":" + srd521.CohortRepeat
	conjurePillar   = srd521.ConjureCelestialSpell
	pillarGoesAlong = conjurePillar + ":" + srd521.PillarMove
)

// fears reports a creature of the fight that has the Frightened condition.
func (s sceneTable) fears(name string) bool {
	s.t.Helper()
	return s.actor2(s.names[name]).Has(srd521.ConditionFrightened)
}

// A Fey spirit strikes from beside its target when it appears, and as a Bonus Action on
// later turns. Whoever it hits fears the caster until the caster's next turn.
func TestIntegrationConjureFey(t *testing.T) {
	s := travelTable(t, "druid", conjureFey)
	s.meets("Rex")
	s.against(40, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
	s.sturdy("Bram", "Rex")
	p := s.previewIntent(castIntent(conjureFey, 7))
	// 10 + 9 hits Armor Class 11. A level 7 slot rolls four dice.
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, s.names["Bram"]), 10, 5, 6, 7, 8))
	has(t, outcomes(r), "Bram: ", "29 psychic damage", "it has the Frightened condition until the start of your next turn, and fears you and the spirit")
	if s.hp(s.names["Bram"]) != 171 || !s.fears("Bram") || s.concentrationOf() == nil {
		t.Fatalf("Bram has %d Hit Points, afraid: %t", s.hp(s.names["Bram"]), s.fears("Bram"))
	}
	s.refused(castIntent(feyAgain, 0), "on your later turns, not on the turn you cast it")
	// A frightened bear doesn't come closer to whom it fears.
	if told := s.misses(); strings.Contains(told, "Bram moved") || s.feet("Bram") != 40 {
		t.Fatal(told)
	}
	if s.fears("Bram") {
		t.Fatal("still afraid on the caster's next turn")
	}

	// The bears have come closer, so the storyteller says whom the spirit can reach.
	again := s.shown(castIntent(feyAgain, 0))
	if again.SceneForm == nil || again.SceneForm.Title != "Whom your Fey spirit can reach" {
		t.Fatalf("%+v", again)
	}
	s.must(s.answer(again.SceneForm, game.SceneAnswers{"inside": {"Rex"}}))
	p = s.previewIntent(castIntent(feyAgain, 0))
	if !p.Available || s.costs(p) != "bonus-action" || len(p.Targets) != 1 || p.Targets[0].ID != s.names["Rex"] {
		t.Fatalf("%+v", p)
	}
	has(t, s.goes(feyAgain, "Rex", 1), "Rex: ", "miss")
	if s.fears("Rex") || s.hp(s.names["Rex"]) != 200 {
		t.Fatal("a miss does something")
	}
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	s.refused(castIntent(feyAgain, 0), "")
}

// An Arcane Sword needs the miniature sword, which the caster keeps. It strikes from beside
// its target when it appears, and as a Bonus Action on later turns.
func TestIntegrationArcaneSword(t *testing.T) {
	const cast, again = srd521.ArcaneSwordSpell, srd521.ArcaneSwordSpell + ":" + srd521.CohortRepeat
	s := newSceneTable(t, "wizard", 6, false, nil)
	s.hold(cast)
	s.emptyHands()
	s.component(srd521.ArcaneSwordFocusID, srd521.ArcaneSwordFocusGP-1)
	s.meets("Bram", "Rex")
	s.against(80, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
	s.sturdy("Bram", "Rex")
	s.refused(castIntent(cast, 7), "Arcane Sword needs a miniature sword you own recorded at 250 GP or more; the cast doesn't use it up.")
	s.component(srd521.ArcaneSwordFocusID, srd521.ArcaneSwordFocusGP)
	p := s.previewIntent(castIntent(cast, 7))
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, s.names["Bram"]), 10, 5, 6, 7, 8))
	has(t, outcomes(r), "Bram: hit (d20 10, total 19): takes 32 force damage")
	if s.hp(s.names["Bram"]) != 200-32 || s.concentrationOf() == nil {
		t.Fatalf("Bram has %d Hit Points", s.hp(s.names["Bram"]))
	}
	s.refused(castIntent(again, 0), "on your later turns, not on the turn you cast it")
	s.misses()
	// Moving the sword doesn't take the miniature.
	s.exec(`DELETE FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.ArcaneSwordFocusID)
	form := s.shown(castIntent(again, 0)).SceneForm
	if form == nil || form.Title != "Whom your Arcane Sword can reach" {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Rex"}}))
	p = s.previewIntent(castIntent(again, 0))
	if !p.Available || s.costs(p) != "bonus-action" || len(p.Targets) != 1 || p.Targets[0].ID != s.names["Rex"] {
		t.Fatalf("%+v", p)
	}
	has(t, s.goes(again, "Rex", 20, 1, 1, 1, 1, 1, 1, 1, 1), "Rex: ", "critical")
	if s.hp(s.names["Rex"]) != 200-11 { // The Evoker adds its modifier only to a cast.
		t.Fatalf("Rex has %d Hit Points", s.hp(s.names["Rex"]))
	}
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	s.refused(castIntent(again, 0), "")
}

// Outside a fight the sword strikes a creature that the storyteller places.
func TestIntegrationArcaneSwordOutsideAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, nil)
	s.hold(srd521.ArcaneSwordSpell)
	s.emptyHands()
	s.component(srd521.ArcaneSwordFocusID, srd521.ArcaneSwordFocusGP)
	s.meets("Bram")
	s.here("Brown Bear", 95, "Bram")
	p := s.previewIntent(castIntent(srd521.ArcaneSwordSpell, 7))
	if !p.Available || len(p.Targets) != 1 {
		t.Fatalf("%+v", p)
	}
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, s.names["Bram"]), 10, 1, 1, 1, 1))), "Bram: hit (d20 10, total 19): takes 10 force damage")
	s.here("Brown Bear", 96, "Bram")
	s.refused(castIntent(srd521.ArcaneSwordSpell, 7), "")
}

// The pillar of light heals whom its caster chooses and burns the others: when it
// appears, when it moves onto them, and when they end their turn in it.
func TestIntegrationConjureCelestial(t *testing.T) {
	s := travelTable(t, "cleric", conjurePillar)
	s.meets("Rex")
	s.against(20, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
	s.sturdy("Bram", "Rex")
	s.exec(`UPDATE player_characters SET hp=50 WHERE id=$1`, s.actor)
	s.trusted(func(tx pgx.Tx, e *combat.Encounter) error { e.SetHP(s.actor, 50); return nil })

	form := s.shown(castIntent(conjurePillar, 7)).SceneForm
	if form == nil || form.Fields[0].ID != "healed" || !form.Fields[0].Player || len(form.Fields[0].Value) != 1 || form.Fields[0].Value[0] != s.actor.String() {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Bram", s.actor.String()}, "healed": {s.actor.String()}}))
	p := s.previewIntent(castIntent(conjurePillar, 7))
	has(t, strings.Join(p.Options, " "), "The Healing Light shines on New Cleric. The Searing Light shines on Bram.")
	// The Life Domain's Supreme Healing takes the highest number on each of the 4d12.
	told := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID), 6, 6, 6, 6, 6, 6, 1)))
	has(t, told, "a pillar of light fills the ruled 10-foot-radius, 40-foot-high Cylinder", "Healing Light: 4d12 (12 + 12 + 12 + 12) +3: 51 Hit Points", "Bram: fails the Dexterity save: takes 36 radiant damage")
	if s.myHP() != 110 || s.hp(s.names["Bram"]) != 164 || s.inZone() != "Bram, New Cleric" {
		t.Fatalf("%d and %d Hit Points; in it %s", s.myHP(), s.hp(s.names["Bram"]), s.inZone())
	}
	s.refused(castIntent(pillarGoesAlong, 0), "move first")
	s.step(combat.EncounterMove)
	s.must(s.answer(s.shown(castIntent(pillarGoesAlong, 0)).SceneForm, game.SceneAnswers{"inside": {"Rex", "Bram"}, "healed": {}}))
	p = s.previewIntent(castIntent(pillarGoesAlong, 0))
	if !p.Available || s.costs(p) != "" {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "It moves onto Rex. The Searing Light shines on Rex.")
	has(t, s.goes(pillarGoesAlong, "", 5, 5, 5, 5, 5, 5, 20), "the pillar of light moves up to 30 feet; in it now: Rex, Bram", "Rex: succeeds on the Dexterity save: takes 15 radiant damage")
	if s.hp(s.names["Rex"]) != 185 || s.hp(s.names["Bram"]) != 164 {
		t.Fatalf("Rex %d, Bram %d", s.hp(s.names["Rex"]), s.hp(s.names["Bram"]))
	}
	s.refused(castIntent(pillarGoesAlong, 0), "You can move the pillar only once on each of your turns.")
	has(t, s.passesTurn(), "Bram fails the Dexterity save against Conjure Celestial (turn-end).", "Rex fails the Dexterity save against Conjure Celestial (turn-end).")
}

// The Healing Light shines again on whoever ends a turn in the pillar, and a higher slot
// makes it brighter.
func TestIntegrationConjureCelestialHealsAtTheEndOfATurn(t *testing.T) {
	s := travelTable(t, "cleric", conjurePillar)
	s.against(60, map[string]string{"Bram": "brown-bear"})
	s.exec(`UPDATE player_characters SET hp=20 WHERE id=$1`, s.actor)
	s.trusted(func(tx pgx.Tx, e *combat.Encounter) error { e.SetHP(s.actor, 20); return nil })
	s.trip(conjurePillar, 8, game.SceneAnswers{"inside": {s.actor.String()}, "healed": {s.actor.String()}})
	if s.myHP() != 93 {
		t.Fatalf("%d Hit Points", s.myHP())
	}
	// It has shone on its caster on this turn, and does again at the end of the next.
	if told := s.misses(); strings.Contains(told, "The Healing Light shines on") {
		t.Fatal(told)
	}
	s.exec(`UPDATE player_characters SET hp=30 WHERE id=$1`, s.actor)
	s.trusted(func(tx pgx.Tx, e *combat.Encounter) error { e.SetHP(s.actor, 30); return nil })
	has(t, s.misses(), "The Healing Light shines on New Cleric (turn-end): it regains 63 Hit Points")
	if s.myHP() != 93 {
		t.Fatalf("%d Hit Points", s.myHP())
	}
}

// Outside a fight the pillar shines when it appears and when it moves.
func TestIntegrationConjureCelestialOutsideAFight(t *testing.T) {
	s := travelTable(t, "cleric", conjurePillar)
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Ash", "Bram"}, "distance_feet": {"40"}, s.block("Bram"): {"Wight"}}))
	s.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, s.names["Ash"])
	bram := s.hp(s.names["Bram"])
	s.trip(conjurePillar, 7, game.SceneAnswers{"inside": {"Ash"}, "healed": {"Ash"}})
	if s.characterHP("Ash") != 70 {
		t.Fatalf("Ash has %d Hit Points", s.characterHP("Ash"))
	}
	has(t, outcomes(s.trip(pillarGoesAlong, 0, game.SceneAnswers{"inside": {"Bram"}, "healed": {}}, 2, 2, 2, 2, 2, 2, 1)), "Bram: fails the Dexterity save: takes 12 radiant damage")
	if s.hp(s.names["Bram"]) != bram-12 {
		t.Fatalf("Bram has %d of %d", s.hp(s.names["Bram"]), bram)
	}
}
