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
	"github.com/jackc/pgx/v5"
)

const (
	freezingSphere = srd521.FreezingSphereSpell
	holdGlobe      = freezingSphere + ":" + srd521.HoldGlobe
	throwGlobe     = freezingSphere + ":" + srd521.ThrowGlobe
	giveGlobe      = freezingSphere + ":" + srd521.GiveGlobe
	dropGlobe      = freezingSphere + ":" + srd521.DropGlobe
	takeGlobe      = freezingSphere + ":" + srd521.TakeGlobe
)

// d6s are the ten dice of a level 6 Freezing Sphere, all showing face, and then the
// saves.
func d6s(face int, saves ...int) []int {
	return append(slices.Repeat([]int{face}, 10), saves...)
}

// iced reports that ice holds a creature of the fight.
func (s sceneTable) iced(name string) bool {
	s.t.Helper()
	return slices.ContainsFunc(s.actor2(s.names[name]).Conditions.Instances, func(i srd521.ConditionInstance) bool { return i.Source == srd521.IceSource })
}

func (s sceneTable) myHP() int {
	s.t.Helper()
	return s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor)
}

// uses are the later uses of a held globe that the sheet lists.
func (s sceneTable) uses() string {
	s.t.Helper()
	var out []string
	for _, spell := range s.sheet().Spellcasting.Spells {
		if spell.ID != freezingSphere {
			continue
		}
		for _, c := range spell.Choices {
			if srd521.GlobeUse(c.ID) {
				out = append(out, c.ID)
			}
		}
	}
	return strings.Join(out, " ")
}

// A Freezing Sphere that strikes water traps whoever swims on the surface in ice, until it
// breaks out or the ice is gone after a minute (#1338).
func TestIntegrationFreezingSphereFreezesWater(t *testing.T) {
	s := travelTable(t, "wizard", freezingSphere)
	s.meets("Rex", "Ula")
	s.against(80, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear", "Ula": "brown-bear"})
	s.sturdy("Bram", "Rex", "Ula")
	form := s.shown(castIntent(freezingSphere, 6)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Bram", "Rex", "Ula"}, "water": {"yes"}, "swimming": {"Bram", "Rex"}}))
	has(t, strings.Join(s.previewIntent(castIntent(freezingSphere, 6)).Options, " "), "The globe strikes water, which freezes 6 inches deep over a 30-foot square for 1 minute. The ice traps Bram and Rex.")
	told := outcomes(s.trip(freezingSphere, 6, nil, d6s(1, 1, 1, 1)...))
	has(t, told, "the water freezes 6 inches deep over a 30-foot square, for 1 minute", "Bram: is trapped in the ice, Restrained until it makes a DC", "Rex: is trapped in the ice")
	if strings.Contains(told, "Ula: is trapped") || !s.iced("Bram") || !s.iced("Rex") || s.iced("Ula") {
		t.Fatal(told)
	}

	// Each takes its action to break out. Nobody does with a 2, and everybody with a 20.
	has(t, s.passesTurn(), "Bram takes its action to break out of the ice with a Strength (Athletics) check and fails.")
	s.far(map[string]int{"Bram": 80, "Rex": 80})
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	has(t, s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 20).Narrative, "Bram takes its action and breaks out of the ice with a Strength (Athletics) check.")
	if s.iced("Bram") || s.iced("Rex") {
		t.Fatal("still trapped")
	}
}

// Without water nothing freezes. The ice holds nobody longer than a minute, and
// a player breaks out of it as other creatures do.
func TestIntegrationIceMelts(t *testing.T) {
	s := travelTable(t, "wizard", freezingSphere)
	s.against(80, map[string]string{"Bram": "brown-bear"})
	s.sturdy("Bram")
	if told := outcomes(s.trip(freezingSphere, 6, game.SceneAnswers{"inside": {"Bram"}, "water": {"no"}}, d6s(1, 1)...)); strings.Contains(told, "ice") || s.iced("Bram") {
		t.Fatal(told)
	}
	s.passesTurn()
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	has(t, outcomes(s.trip(freezingSphere, 6, game.SceneAnswers{"inside": {"Bram", s.actor.String()}, "water": {"yes"}, "swimming": {s.actor.String(), "Bram"}}, d6s(1, 1, 1)...)), "is trapped in the ice")
	if me := s.actor2(s.actor); !me.Has(srd521.ConditionRestrained) {
		t.Fatalf("%+v", me.Conditions)
	}
	escape := game.ActionIntent{Kind: combat.EncounterEscape, Skill: "athletics"}
	s.passesTurn()
	has(t, strings.Join(s.previewIntent(escape).Options, " "), "breaks you out of the ice.")
	s.refused(game.ActionIntent{Kind: combat.EncounterEscape, Skill: "acrobatics"}, "ice are escaped with a Strength (Athletics) check.")
	told := ""
	for range 10 {
		told += s.passesTurn()
	}
	has(t, told, "The ice that holds Bram is gone.", "The ice that holds New Wizard is gone.")
	if s.iced("Bram") || s.actor2(s.actor).Has(srd521.ConditionRestrained) {
		t.Fatal("the ice stays")
	}
}

// The caster can hold the globe back. It hurts nobody until somebody throws it, and that
// takes no other slot (#1339).
func TestIntegrationHeldGlobeIsThrown(t *testing.T) {
	s := travelTable(t, "wizard", freezingSphere)
	s.meets("Rex")
	s.against(80, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
	s.sturdy("Bram", "Rex")
	if s.uses() != "" {
		t.Fatal(s.uses())
	}
	s.refused(castIntent(throwGlobe, 0), "You have no live globe of Freezing Sphere.")
	p := s.previewIntent(castIntent(holdGlobe, 7))
	if !p.Available || s.shown(castIntent(holdGlobe, 7)).SceneForm != nil {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "The globe stays in your hand and hurts nobody yet.", "11d6 Cold damage")
	bram, rex := s.hp(s.names["Bram"]), s.hp(s.names["Rex"])
	has(t, outcomes(s.trip(holdGlobe, 7, nil)), "holds the globe back. Unthrown, it explodes in 1 minute, wherever it is then")
	if s.hp(s.names["Bram"]) != bram || s.slotsSpent(7) != 1 || s.uses() != "throw-globe give-globe drop-globe" {
		t.Fatalf("Bram %d of %d, %d slots, %s", s.hp(s.names["Bram"]), bram, s.slotsSpent(7), s.uses())
	}
	if s.shown(castIntent(throwGlobe, 0)).Available {
		t.Fatal("the throw takes no action")
	}
	s.passesTurn()
	s.refill()
	s.refused(castIntent(holdGlobe, 6), "You still have a globe of Freezing Sphere that hasn't exploded.")

	s.refused(castIntent(throwGlobe, 0), "The GM has to say who is within 60 feet of where the globe shatters.")
	form := s.shown(castIntent(throwGlobe, 0)).SceneForm
	if form == nil || form.Title != "Where the globe shatters" {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Bram", "Rex"}, "water": {"yes"}, "swimming": {"Rex"}}))
	p = s.previewIntent(castIntent(throwGlobe, 0))
	if !p.Available || s.costs(p) != "action" {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "You throw the globe up to 40 feet.", "Around that place: Bram, Rex.", "The ice traps Rex.")
	told := outcomes(s.trip(throwGlobe, 0, nil, append(slices.Repeat([]int{2}, 11), 1, 20)...))
	has(t, told, "the globe shatters: 11d6 cold damage", "Bram: fails the Constitution save", "Rex: succeeds on the Constitution save", "Rex: is trapped in the ice")
	if lost := bram - s.hp(s.names["Bram"]); lost < 22 || rex-s.hp(s.names["Rex"]) != lost/2 || s.slotsSpent(6)+s.slotsSpent(7) != 0 || s.uses() != "" || !s.iced("Rex") {
		t.Fatalf("Bram lost %d, Rex has %d of %d: %s", lost, s.hp(s.names["Rex"]), rex, told)
	}
	s.refused(castIntent(throwGlobe, 0), "You have no live globe of Freezing Sphere.")
}

// A globe in the caster's hand can't reach anybody who is more than 100 feet away: 40
// feet of throw and 60 feet of ice.
func TestIntegrationHeldGlobeReach(t *testing.T) {
	s := travelTable(t, "wizard", freezingSphere)
	s.near(101, "Bram")
	s.trip(holdGlobe, 6, nil)
	form := s.shown(castIntent(throwGlobe, 0)).SceneForm
	if form == nil {
		t.Fatal("no form")
	}
	for _, o := range form.Fields[0].Options {
		if o.ID == s.names["Bram"].String() {
			t.Fatalf("offered: %+v", form.Fields[0])
		}
	}
	s.near(100, "Bram")
	bram := s.hp(s.names["Bram"])
	has(t, outcomes(s.trip(throwGlobe, 0, game.SceneAnswers{"inside": {"Bram"}, "water": {"no"}}, d6s(1, 1)...)), "the globe shatters: 10d6 cold damage", "Bram: fails the Constitution save")
	if s.hp(s.names["Bram"]) >= bram || s.uses() != "" {
		t.Fatalf("Bram has %d of %d", s.hp(s.names["Bram"]), bram)
	}
}

// The globe can lie on the ground, and go from hand to hand. Unthrown, it explodes when
// its minute is over, around whoever is near it then.
func TestIntegrationHeldGlobeExplodesByItself(t *testing.T) {
	s := travelTable(t, "wizard", freezingSphere)
	s.meets("Rex")
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bram", "Rex"}, "touch": {"Bram"}, "willing": {"Bram"}, "distance_feet": {"90"}, s.block("Bram"): {"Wight"}, s.block("Rex"): {"Wight"}}))
	near := game.SceneSubject{Spell: freezingSphere, Choice: "globe"}
	s.trip(holdGlobe, 6, nil)
	if s.live()[near] != nil {
		t.Fatal("asked while the caster has the globe")
	}
	has(t, s.follow(dropGlobe), "sets the globe down, and it doesn't shatter")
	s.mustTell("has set a small frozen globe down (Freezing Sphere): in 60 seconds at the latest it explodes")
	if s.uses() != "take-globe" {
		t.Fatal(s.uses())
	}
	s.refused(castIntent(throwGlobe, 0), "Nobody holds the globe. Pick it up first.")
	has(t, s.follow(takeGlobe), "has the globe again")
	has(t, s.takesHold(castIntent(giveGlobe, 0), "Bram"), "Bram: takes the globe")
	s.mustTell("has given a small frozen globe to Bram (Freezing Sphere)")
	if s.uses() != "throw-globe take-globe" {
		t.Fatal(s.uses())
	}
	form := s.live()[near]
	if form == nil || !strings.Contains(form.Help, "Bram has it.") {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Rex"}}))
	bram, rex, me := s.hp(s.names["Bram"]), s.hp(s.names["Rex"]), s.myHP()
	s.passes(60)
	told := s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: "ability-check", Skill: "arcana"}), uuid.Nil), 1).Narrative
	has(t, told, "The globe of Freezing Sphere explodes: its minute is over.")
	if s.hp(s.names["Bram"]) >= bram || s.hp(s.names["Rex"]) >= rex || s.myHP() != me || s.uses() != "" {
		t.Fatal(told)
	}
}

// In a fight an ally that has the globe throws it as its action, on its own turn, and a
// globe that nobody threw explodes after ten rounds.
func TestIntegrationHeldGlobeInAFight(t *testing.T) {
	s := travelTable(t, "wizard", freezingSphere)
	s.hold(fingerOfDeath)
	s.against(20, map[string]string{"Bram": srd521.FoePriestAcolyte})
	s.takesHold(castIntent(fingerOfDeath, 7), "Bram", 1, 1, 1, 1, 1, 1, 1, 1)
	zombie := s.named("Bram (Zombie)")
	s.meets("Rex")
	s.against(80, map[string]string{"Rex": "brown-bear"})
	s.sturdy("Rex")
	rex := s.names["Rex"]
	full := s.hp(rex)

	s.trip(holdGlobe, 6, nil)
	if s.encounter().DistanceTo(zombie) > 5 {
		s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Place(zombie, 5); return nil })
	}
	p := s.previewIntent(castIntent(giveGlobe, 0))
	if !p.Available || s.costs(p) != "" || len(p.Targets) != 1 {
		t.Fatalf("%+v", p)
	}
	s.roll(s.request(p, zombie))
	form := s.shown(castIntent(throwGlobe, 0)).SceneForm
	if form == nil || !strings.HasPrefix(form.Help, "Bram (Zombie) throws the globe") {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"inside": {"Rex"}, "water": {"no"}}))
	p = s.previewIntent(castIntent(throwGlobe, 0))
	if !p.Available || s.costs(p) != "" {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "Bram (Zombie) throws the globe up to 40 feet on its next turn, as its action.")
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID)))), "Bram (Zombie): throws the globe on its next turn")
	if s.hp(rex) != full {
		t.Fatal("it threw at once")
	}
	has(t, s.passesTurn(), "Bram (Zombie) throws the globe of Freezing Sphere, and it shatters. It deals 10d6 cold damage", "Rex fails the Constitution save: takes")
	if s.hp(rex) >= full || s.uses() != "" {
		t.Fatalf("Rex has %d of %d, %s", s.hp(rex), full, s.uses())
	}

	s.sturdy("Rex")
	s.trip(holdGlobe, 6, nil)
	me, told := s.myHP(), ""
	for range 9 {
		told += s.passesTurn()
	}
	if strings.Contains(told, "explodes") {
		t.Fatal(told)
	}
	has(t, s.passesTurn(), "The globe of Freezing Sphere explodes: its minute is over. It deals 10d6 cold damage", "New Wizard fails the Constitution save")
	if s.myHP() >= me || s.uses() != "" {
		t.Fatalf("%d of %d", s.myHP(), me)
	}
}
