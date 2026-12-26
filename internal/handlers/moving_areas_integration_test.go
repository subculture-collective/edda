//go:build integration

package handlers_test

import (
	"cmp"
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
	flamingSphere = srd521.FlamingSphereSpell
	sphereRoll    = flamingSphere + ":" + srd521.SphereRoll
	moonbeam      = srd521.MoonbeamSpell
	beamMove      = moonbeam + ":" + srd521.BeamMove
)

// inZone lists who the live area holds, by name.
func (s sceneTable) inZone() string {
	s.t.Helper()
	e := s.encounter()
	if e.Zone == nil {
		return "no area"
	}
	var names []string
	for _, a := range e.Actors {
		if slices.Contains(e.Zone.Members, a.ID) {
			names = append(names, a.Name)
		}
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// sturdy gives creatures of the fight 200 Hit Points.
func (s sceneTable) sturdy(names ...string) {
	s.t.Helper()
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for _, name := range names {
			s.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, s.names[name])
			e.SetHP(s.names[name], 200)
		}
		return nil
	})
}

// costs are the resources that an action takes.
func (s sceneTable) costs(p *game.ActionPreview) string {
	s.t.Helper()
	var ids []string
	for _, c := range p.Costs {
		ids = append(ids, c.ResourceID)
	}
	return strings.Join(ids, " ")
}

// A Flaming Sphere burns whoever ends its turn beside it, and a Bonus Action rolls it
// into somebody, on the turn of the cast too (#1330).
func TestIntegrationFlamingSphere(t *testing.T) {
	s := travelTable(t, "wizard", flamingSphere)
	s.meets("Rex")
	crate := s.flammable("Crate")
	s.against(60, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
	s.sturdy("Bram", "Rex")
	bram, rex := s.hp(s.names["Bram"]), s.hp(s.names["Rex"])
	told := outcomes(s.trip(flamingSphere, 3, game.SceneAnswers{"inside": {"Bram"}, "objects": {crate.String()}}))
	has(t, told, "a 5-foot-diameter sphere of fire appears", "ruled that near: Bram", "Crate: starts burning")
	if s.hp(s.names["Bram"]) != bram || !s.burns("Crate") || s.inZone() != "Bram" {
		t.Fatalf("%s; in it %s", told, s.inZone())
	}

	s.refused(castIntent(sphereRoll, 0), "The GM has to say who is near the sphere once it has rolled.")
	form := s.shown(castIntent(sphereRoll, 0)).SceneForm
	if form == nil || form.Fields[0].ID != "rammed" || form.Title != "Where the Flaming Sphere rolls" {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"rammed": {"Rex"}}))
	p := s.previewIntent(castIntent(sphereRoll, 0))
	if !p.Available || s.costs(p) != "bonus-action" {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "It rolls into Rex, who saves at once, and stops there.")
	// Three dice of a level 3 slot, and a failed save.
	has(t, outcomes(s.trip(sphereRoll, 0, nil, 4, 5, 6, 1)), "the sphere rolls into Rex and stops there; within 5 feet of it now: Rex", "Rex: fails the Dexterity save: takes 15 fire damage")
	if s.hp(s.names["Rex"]) != rex-15 || s.hp(s.names["Bram"]) != bram || s.inZone() != "Rex" {
		t.Fatalf("Rex %d of %d, in it %s", s.hp(s.names["Rex"]), rex, s.inZone())
	}
	if s.shown(castIntent(sphereRoll, 0)).Available {
		t.Fatal("it rolls twice in a turn")
	}

	// The ram is a save of its own: Rex saves again when it ends its turn there.
	told = s.passesTurn()
	has(t, told, "Rex fails the Dexterity save against Flaming Sphere (turn-end). It takes 18 fire damage.")
	if strings.Contains(told, "Bram fails") {
		t.Fatal(told)
	}
	s.must(s.answer(s.shown(castIntent(sphereRoll, 0)).SceneForm, game.SceneAnswers{"inside": {"Bram"}}))
	has(t, outcomes(s.trip(sphereRoll, 0, nil)), "the sphere rolls up to 30 feet; within 5 feet of it now: Bram")
	if s.inZone() != "Bram" {
		t.Fatal(s.inZone())
	}
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	s.refused(castIntent(sphereRoll, 0), "You have no live Flaming Sphere.")
}

// Outside a fight the sphere rolls too. In the dark it lights up whoever it is ruled to
// reach, and a fight that starts finds it where it is.
func TestIntegrationFlamingSphereOutsideAFight(t *testing.T) {
	s := travelTable(t, "wizard", flamingSphere)
	s.near(40, "Bram")
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_scene_light}',jsonb_build_object('profile','scene-light-v1','location_id',current_location_id,'light',jsonb_build_object($1::text,'dark',$2::text,'dark'))) WHERE id=$1::uuid`, s.actor.String(), s.names["Bram"].String())
	form := s.shown(castIntent(flamingSphere, 2)).SceneForm
	if !slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "bright" }) {
		t.Fatalf("the sphere's light isn't asked for: %+v", form.Fields)
	}
	s.trip(flamingSphere, 2, game.SceneAnswers{"dim": {s.actor.String()}})
	bram := s.hp(s.names["Bram"])
	roll := s.shown(castIntent(sphereRoll, 0))
	if roll.SceneForm == nil {
		t.Fatalf("%+v", roll)
	}
	s.must(s.answer(roll.SceneForm, game.SceneAnswers{"rammed": {"Bram"}, "dim": {s.actor.String()}}))
	has(t, outcomes(s.trip(sphereRoll, 0, nil, 3, 4, 20)), "the sphere rolls into Bram and stops there", "Bram: succeeds on the Dexterity save: takes 3 fire damage")
	if s.hp(s.names["Bram"]) != bram-3 {
		t.Fatalf("Bram has %d of %d", s.hp(s.names["Bram"]), bram)
	}
	s.enlists(40, "Bram")
	light := s.encounter().Light.Levels
	if s.inZone() != "Bram" || light[s.names["Bram"]] != combat.LightBright || light[s.actor] != combat.LightDim {
		t.Fatalf("in it %s, light %v", s.inZone(), light)
	}
	has(t, s.passesTurn(), "Bram fails the Dexterity save against Flaming Sphere (turn-end).")
}

// A Magic action on a later turn moves a Moonbeam onto somebody, who saves at once.
func TestIntegrationMoonbeamMoves(t *testing.T) {
	s := travelTable(t, "druid", moonbeam)
	s.meets("Rex")
	s.against(80, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
	s.sturdy("Bram", "Rex")
	has(t, outcomes(s.trip(moonbeam, 2, game.SceneAnswers{"inside": {"Bram"}}, 5, 5, 20)), "Bram: succeeds on the Constitution save: takes 5 radiant damage")
	s.refused(castIntent(beamMove, 0), "not on the turn you cast the spell")
	s.passesTurn()
	s.refused(castIntent(beamMove, 0), "The GM has to say who stands in the beam once it has moved.")
	s.must(s.answer(s.shown(castIntent(beamMove, 0)).SceneForm, game.SceneAnswers{"inside": {"Bram", "Rex"}}))
	p := s.previewIntent(castIntent(beamMove, 0))
	if !p.Available || s.costs(p) != "magic-action" {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "It moves onto Rex, and each saves at once.")
	bram, rex := s.hp(s.names["Bram"]), s.hp(s.names["Rex"])
	has(t, outcomes(s.trip(beamMove, 0, nil, 10, 9, 1)), "the beam moves up to 60 feet; in it now: Bram, Rex", "Rex: fails the Constitution save: takes 19 radiant damage")
	if s.hp(s.names["Rex"]) != rex-19 || s.hp(s.names["Bram"]) != bram || s.inZone() != "Bram, Rex" {
		t.Fatalf("Rex %d of %d, Bram %d of %d, in it %s", s.hp(s.names["Rex"]), rex, s.hp(s.names["Bram"]), bram, s.inZone())
	}
	if s.shown(castIntent(beamMove, 0)).Available {
		t.Fatal("it moves twice in a turn")
	}
	told := s.passesTurn()
	has(t, told, "Bram fails the Constitution save against Moonbeam (turn-end).", "Rex fails the Constitution save against Moonbeam (turn-end).")
}

// A beam that has struck nobody yet moves onto a creature like any other.
func TestIntegrationMoonbeamMovesFromAnEmptySpot(t *testing.T) {
	s := travelTable(t, "druid", moonbeam)
	s.against(80, map[string]string{"Bram": "brown-bear"})
	s.sturdy("Bram")
	s.trip(moonbeam, 2, game.SceneAnswers{"inside": {}}, 5, 5)
	s.passesTurn()
	s.must(s.answer(s.shown(castIntent(beamMove, 0)).SceneForm, game.SceneAnswers{"inside": {"Bram"}}))
	has(t, outcomes(s.trip(beamMove, 0, nil, 10, 9, 1)), "Bram: fails the Constitution save: takes 19 radiant damage")
}

// Whoever has shape-shifted has its true form back after a failed save, and keeps it
// until it leaves the beam.
func TestIntegrationMoonbeamEndsShapes(t *testing.T) {
	s := travelTable(t, "druid", moonbeam)
	s.against(20, map[string]string{"Bram": srd521.FoeQuasit})
	s.sturdy("Bram")
	bram := s.names["Bram"]
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.NPCTactic = "shape-shift-bat"; return nil })
	has(t, s.passesTurn(), "Bram takes the form of a bat")
	form := func() string {
		return cmp.Or(s.encounter().Foe.Form, "its own")
	}
	if form() != "bat" || s.actor2(bram).Speed != 10 {
		t.Fatalf("a %s at Speed %d", form(), s.actor2(bram).Speed)
	}
	has(t, outcomes(s.trip(moonbeam, 2, game.SceneAnswers{"inside": {"Bram", s.actor.String()}}, 1, 1, 1, 1, 20, 20)),
		"Bram: fails the Constitution save: takes 2 radiant damage", "it reverts to its true form and can't shape-shift until it leaves the beam", "succeeds on the Constitution save")
	if form() != "its own" || s.actor2(bram).Speed != 40 {
		t.Fatalf("a %s at Speed %d", form(), s.actor2(bram).Speed)
	}

	// The druid is in the beam as a wolf, and is itself again at the end of its turn.
	_, revision, err := srd521.WildShapeRecord("wolf")
	s.must(err)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,wild_shape}',$2::jsonb) WHERE id=$1`, s.actor, s.encode(map[string]any{"form": "wolf", "revision": revision, "started_at": 0, "until": 1000000, "equipment": srd521.EquipmentMerge}))
	// It has saved on the turn of the cast, so its next turn's end counts. It keeps its
	// Concentration, and Bram attacks once and misses.
	if told := s.passesTurn(); strings.Contains(told, "takes the form") || strings.Contains(told, "New Druid fails") || form() != "its own" {
		t.Fatalf("a %s: %s", form(), told)
	}
	has(t, s.ends(1, 1, 1, 20, 2, 1, 1, 1, 1), "New Druid fails the Constitution save against Moonbeam (turn-end). It takes 2 radiant damage. Concentration maintained after damage. It reverts to its true form and can't shape-shift until it leaves the beam.")
	if s.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats#>'{srd521,features,wild_shape}' IS NOT NULL`, s.actor) != 0 {
		t.Fatal("still a wolf")
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterWildShape, EntryID: "wolf"}, srd521.MoonbeamHolds)
}
