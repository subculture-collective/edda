//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

const prismaticFlat = srd521.PrismaticWallSpell + ":" + srd521.WallFlat

// ones are the dice of a layer that deals 12 damage, and the saving throw against it.
func ones(save int) []int { return append(slices.Repeat([]int{1}, 12), save) }

// breaksLayers destroys the first n layers of the wall outside a fight.
func (s sceneTable) breaksLayers(n int) {
	s.t.Helper()
	for i, plan := range []tools.WallHarm{
		{Damage: 25, DamageType: "cold"}, {Means: srd521.MeansWind}, {Damage: 60, DamageType: "force"}, {Means: srd521.MeansPassage},
		{Damage: 25, DamageType: "fire"}, {Means: srd521.MeansDaylight}, {Means: srd521.MeansDispel},
	}[:n] {
		plan.Spell = "Prismatic Wall"
		has(s.t, s.harmed(plan), "The "+srd521.PrismaticLayers()[i].Color+" layer", "destroyed.")
	}
}

// The light blinds a foe near it and keeps it from the caster, who walks through.
func TestIntegrationPrismaticWallInAFight(t *testing.T) {
	s := wallTable(t, srd521.PrismaticWallSpell, srd521.FireBoltSpell)
	s.enlists(20, "Bram")
	form := s.shown(castIntent(prismaticFlat, 9)).SceneForm
	if form == nil || !slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "free" }) {
		t.Fatalf("nobody asks whom it spares: %+v", form)
	}
	has(t, s.wall(prismaticFlat, 9, game.SceneAnswers{"who": {"Bram"}}), "Opaque light in seven colors", "up to 90 feet long")
	if s.behind("Bram") != "Prismatic Wall, total cover" || s.concentrationOf() != nil {
		t.Fatalf("Bram is behind %q", s.behind("Bram"))
	}
	s.refused(castIntent(srd521.FireBoltSpell, 0), "No eligible known target")
	has(t, s.ends(1), "Bram is near the Prismatic Wall and fails the Constitution save: it is Blinded for 1 minute.", "The Prismatic Wall keeps Bram from you.")
	if !s.actor2(s.names["Bram"]).Has(srd521.ConditionBlinded) {
		t.Fatalf("Bram sees: %+v", s.actor2(s.names["Bram"]))
	}
	// One that sees nothing isn't blinded again.
	hp := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor)
	has(t, s.ends(), "The Prismatic Wall keeps Bram from you.")
	s.steps(combat.EncounterApproach, 3)
	if s.behind("Bram") != "" || s.feet("Bram") != 5 || s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor) != hp {
		t.Fatalf("%d feet from Bram, behind %q", s.feet("Bram"), s.behind("Bram"))
	}
	if got := s.shut(); !strings.Contains(got, "Bram, ") {
		t.Fatalf("on the other side: %q", got)
	}
	// After a minute it sees again, and has to look into the light once more.
	told := ""
	for range 12 {
		if told = s.passesTurn(); strings.Contains(told, "no longer blinds") {
			break
		}
	}
	has(t, told, "The light of the Prismatic Wall no longer blinds Bram.", "Bram is near the Prismatic Wall and ")
}

// passesTurn ends the caster's turn with every die on 2, back on full Hit Points.
func (s sceneTable) passesTurn() string {
	s.t.Helper()
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	p := s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn})
	return s.confirm(s.request(p, uuid.Nil), 2).Narrative
}

// A bear doesn't know better than to walk through the last two layers: it is held fast,
// and then gone from this plane.
func TestIntegrationPrismaticWallTakesABear(t *testing.T) {
	s := wallTable(t, srd521.PrismaticWallSpell)
	s.here("Brown Bear", 45, "Bram")
	s.wall(prismaticFlat, 9, game.SceneAnswers{"who": {"Bram"}})
	s.breaksLayers(5)
	s.mustTell("Layers left, in order: indigo and violet.")
	s.against(45, map[string]string{"Bram": "brown-bear"})
	if s.behind("Bram") != "Prismatic Wall, total cover" {
		t.Fatalf("Bram is behind %q", s.behind("Bram"))
	}
	// Restrained by the indigo layer, it saves against the violet one with Disadvantage.
	told := s.ends(20, 1, 1, 1, 1, 1)
	has(t, told, "Bram is near the Prismatic Wall and succeeds on the Constitution save: the light doesn't blind it.",
		"Bram goes through the Prismatic Wall.", "Indigo: it fails the Dexterity save: it is Restrained and repeats a Constitution save",
		"Violet: it fails the Dexterity save (Restrained gives Disadvantage): it is Blinded until a Wisdom save at the start of your next turn.",
		"The creature is transported to another plane.")
	if s.word(`SELECT COALESCE(location_id::text,'nowhere') FROM npcs WHERE id=$1`, s.names["Bram"]) != "nowhere" {
		t.Fatal("Bram is still here")
	}
}

// Outside a fight the storyteller says who comes near, who goes through and what breaks
// the layers.
func TestIntegrationPrismaticWallInTheStory(t *testing.T) {
	s := wallTable(t, srd521.PrismaticWallSpell, srd521.DispelMagicLow)
	s.meets("Bones", "Rattle")
	s.near(20, "Bram", "Bones", "Rattle")
	s.wall(prismaticFlat, 9, game.SceneAnswers{"who": {"Bram", "Bones", "Rattle"}, "free": {"Rattle"}})
	s.mustTell("The next layer is the red one (AC 10), and only this destroys it: 25 Cold damage.")
	wall := func(names ...string) tools.WallHarm {
		plan := tools.WallHarm{Spell: "Prismatic Wall"}
		for _, name := range names {
			plan.Creatures = append(plan.Creatures, s.warded(name)...)
		}
		return plan
	}
	near := wall("Bones", "Rattle")
	near.Near = true
	has(t, s.harmed(near, 1), "Bones fails the Constitution save: it is Blinded for 1 minute.", "Rattle is near the light without harm.")
	jump := wall("Bones")
	jump.Teleports = true
	has(t, s.harmed(jump), "Bones gets to the other side unharmed.")
	has(t, s.harmed(jump), "Bones gets to the other side unharmed.")
	has(t, s.harmed(wall("Rattle")), "Rattle gets to the other side unharmed.")

	// Bram takes 6 damage from each of four layers, and Poison does nothing to a Wight.
	hp := s.hp(s.names["Bram"])
	faces := []int{}
	for range 5 {
		faces = append(faces, ones(20)...)
	}
	has(t, s.harmed(wall("Bram"), append(faces, 1, 1, 20, 1, 1, 1)...), "Bram goes through the light. Red: it succeeds on the Dexterity save and takes 6 Fire damage",
		"Indigo: it fails the Dexterity save: it is Restrained.", "Violet: it fails the Dexterity save: it is Blinded.",
		"A few seconds later it succeeds on the Wisdom save and can see again.", "Within half a minute it turns to stone (Constitution saves: 0 succeeded, 3 failed). It is Petrified")
	if got := s.hp(s.names["Bram"]); got != hp-24 || !strings.Contains(s.word(`SELECT properties->>'srd521_conditions' FROM npcs WHERE id=$1`, s.names["Bram"]), "petrified") {
		t.Fatalf("%d of %d Hit Points", got, hp)
	}

	// Each layer falls only to its own means.
	has(t, s.harmed(tools.WallHarm{Spell: "Prismatic Wall", Damage: 80, DamageType: "fire"}), "The red layer of the Prismatic Wall is the next one, and only this destroys it: 25 Cold damage. Nothing happens to the wall.")
	has(t, s.harmed(tools.WallHarm{Spell: "Prismatic Wall", Damage: 10, DamageType: "cold"}), "takes 10 Cold damage. 15 more destroys it.")
	s.mustTell("only this destroys it: 15 more Cold damage")
	if _, target := s.effect(9, "Prismatic Wall"); target != nil {
		t.Fatalf("Dispel Magic can end it: %+v", target)
	}
	s.breaksLayers(6)
	has(t, s.shownMagic(srd521.PrismaticWallSpell), "layers left: violet")

	// The violet layer alone takes Bones to another plane.
	has(t, s.harmed(wall("Bones"), 1, 1), "Violet: it fails the Dexterity save: it is Blinded.", "fails the Wisdom save and can see again, but it is on another plane of existence")
	if s.word(`SELECT COALESCE(location_id::text,'nowhere') FROM npcs WHERE id=$1`, s.names["Bones"]) != "nowhere" {
		t.Fatal("Bones is still here")
	}
	has(t, s.dispels(9, "Prismatic Wall", 1), "Prismatic Wall: the spell ends")
	if s.shut() != "no wall" {
		t.Fatalf("still there: %q", s.shut())
	}
}

// What the light did in the story is there when a fight starts. A globe keeps the
// arrows off its caster, and it lights up the dark.
func TestIntegrationPrismaticGlobe(t *testing.T) {
	s := wallTable(t, srd521.PrismaticWallSpell)
	s.near(40, "Bram")
	has(t, s.wall(srd521.PrismaticWallSpell+":"+srd521.WallGlobe, 9, game.SceneAnswers{"who": {s.actor.String()}}), "a globe up to 30 feet across")
	near := tools.WallHarm{Spell: "Prismatic Wall", Creatures: s.warded("Bram"), Near: true}
	s.harmed(near, 1)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_scene_light}',jsonb_build_object('profile','scene-light-v1','location_id',current_location_id,'light',jsonb_build_object($1::text,'dark',$2::text,'dark'))) WHERE id=$1::uuid`, s.actor.String(), s.names["Bram"].String())
	s.enlists(40, "Bram")
	if !s.actor2(s.names["Bram"]).Has(srd521.ConditionBlinded) || s.behind("Bram") != "Prismatic Wall, total cover" {
		t.Fatalf("%+v behind %q", s.actor2(s.names["Bram"]), s.behind("Bram"))
	}
	has(t, s.ends(), "The Prismatic Wall keeps Bram from you.")
	for id, level := range s.encounter().Light.Levels {
		if level != combat.LightBright {
			t.Fatalf("%s light at %s", level, id)
		}
	}
}

// The wall is gone once its last layer is, and after 10 minutes.
func TestIntegrationPrismaticWallEnds(t *testing.T) {
	s := wallTable(t, srd521.PrismaticWallSpell)
	s.near(40, "Bram")
	for _, end := range []func(){func() { s.breaksLayers(7) }, func() { s.passes(600) }} {
		s.wall(prismaticFlat, 9, game.SceneAnswers{"who": {"Bram"}})
		if end(); s.shut() != "no wall" {
			t.Fatalf("still there: %q", s.shut())
		}
	}
}
