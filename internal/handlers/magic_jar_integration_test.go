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

const (
	magicJar  = srd521.MagicJarSpell
	possess   = magicJar + ":" + srd521.StoryPossess
	toOwnBody = magicJar + ":" + srd521.StoryReturn
	toJar     = magicJar + ":" + srd521.StoryToJar
	takeJar   = magicJar + ":" + srd521.StoryTakeJar
	leaveJar  = magicJar + ":" + srd521.StoryLeaveJar
)

// jarTable is a wizard whose soul is in the container of a Magic Jar, with Bram, a Spy, 30
// feet away.
func jarTable(t *testing.T, spells ...string) sceneTable {
	t.Helper()
	s := travelTable(t, "wizard", append(spells, magicJar)...)
	s.component(srd521.SoulGemID, srd521.SoulGemMinGP)
	s.exec(`UPDATE player_characters SET hp=max_hp-3 WHERE id=$1`, s.actor)
	s.trip(magicJar, 6, nil)
	s.here("Spy", 30, "Bram")
	return s
}

// jar is the caster's live Magic Jar.
func (s sceneTable) jar() game.StoryMagic {
	s.t.Helper()
	for _, m := range s.storyMagic() {
		if m.Jar != nil {
			return m
		}
	}
	s.t.Fatalf("no Magic Jar: %+v", s.storyMagic())
	return game.StoryMagic{}
}

// possesses sends the caster's soul into a creature that shows this face on its save.
func (s sceneTable) possesses(name string, face int) string {
	s.t.Helper()
	s.refill()
	return s.at(possess, 0, name, face)
}

// carries are the names of the things on a character, and how much gold is in a pouch.
func (s sceneTable) carries(worn bool) []string {
	s.t.Helper()
	return strings.Split(s.word(`SELECT COALESCE(string_agg(regexp_replace(name,' \([0-9]+ GP\)$','')||COALESCE(' '||(properties->>'srd521_gold'),''),', ' ORDER BY name),'') FROM items WHERE player_character_id=$1 AND quantity>0 AND (equipped OR NOT $2)`, s.actor, worn), ", ")
}

func (s sceneTable) dead(name string) bool {
	s.t.Helper()
	return s.word(`SELECT COALESCE((SELECT stats#>>'{srd521_death_saves,dead}' FROM player_characters WHERE id=$1),(SELECT (NOT alive)::text FROM npcs WHERE id=$1),'')`, s.names[name]) == "true"
}

// The soul goes into the gem, and all it can do from there is to come back or to possess
// somebody (#1898).
func TestIntegrationMagicJarPutsTheSoulInAContainer(t *testing.T) {
	s := travelTable(t, "wizard", magicJar, srd521.FireballSpell)
	cast := castIntent(magicJar, 6)
	s.refused(cast, "Magic Jar needs a gem, crystal or reliquary you own recorded at 500 GP or more.")
	s.component(srd521.SoulGemID, srd521.SoulGemMinGP)
	s.emptyHands()
	before, things := s.clock(), s.carries(false)
	has(t, outcomes(s.trip(magicJar, 6, nil)), "The caster's body falls into a catatonic state as their soul enters the container")
	if s.left(srd521.SoulGemID) != 0 || s.slotsSpent(6) != 1 || s.clock() != before+60 {
		t.Fatalf("%d gems, %d slots, %d seconds", s.left(srd521.SoulGemID), s.slotsSpent(6), s.clock()-before)
	}
	has(t, s.shownMagic(magicJar), "your soul is in the container", "your own body lies in")
	s.mustTell("has cast Magic Jar, and their soul is in the container")
	s.mustTell("can't speak, move, act or take Reactions")
	if !s.lists(possess) || !s.lists(toOwnBody) || s.lists(toJar) || s.lists(takeJar) || s.lists(leaveJar) {
		t.Fatalf("%+v", s.sheet().Spellcasting.Spells)
	}
	s.refill()
	const only = "Your soul is in the container of Magic Jar. From there you can only possess a Humanoid or go back to your own body."
	for _, intent := range []game.ActionIntent{cast, castIntent(srd521.FireballSpell, 3), {Kind: srd521.LongRest}, {Kind: srd521.ShortRest}, {Kind: combat.EncounterStart}} {
		s.refused(intent, only)
	}
	s.refused(castIntent(possess, 0), "No Humanoid you know of is within 100 feet of the container and in sight.")
	s.meets("Pip")
	s.here("Cat", 20, "Pip")
	s.refused(castIntent(possess, 0), "Pip isn't a Humanoid.")
	s.here("Spy", 101, "Bram")
	s.refused(castIntent(possess, 0), "No Humanoid you know of is within 100 feet of the container")
	_, err := game.NewStoryService(testPool).StageFight(t.Context(), s.campaign, s.actor, tools.FightPlan{Foes: []tools.PlannedFoe{{Name: "Bones", StatBlock: "skeleton"}}, DistanceFeet: 20, Light: "bright"})
	if err == nil || !strings.Contains(err.Error(), "in the container of Magic Jar") {
		t.Fatalf("a fight against a soul: %v", err)
	}

	// Back in its body the soul finds everything as it was, and the gem is gone.
	p := s.previewIntent(castIntent(toOwnBody, 0))
	if !containsCost(p.Costs, "action", 1) {
		t.Fatalf("%+v", p.Costs)
	}
	has(t, s.follow(toOwnBody), "is over, and the container is destroyed", "is back in their own body")
	if len(s.storyMagic()) != 0 || s.left(srd521.SoulGemID) != 0 || s.dead("me") || len(s.carries(false)) != len(things)-1+s.left(srd521.SoulGemID) {
		t.Fatalf("%+v, carries %v, had %v", s.storyMagic(), s.carries(false), things)
	}
	s.previewIntent(castIntent(srd521.FireballSpell, 3))
}

// A Humanoid that fails a Charisma save loses its body to the caster, who has its Hit
// Points, Strength, Dexterity, Constitution, Speed, senses and things, and keeps the rest
// (#1899, #1900).
func TestIntegrationMagicJarPossessesAHumanoid(t *testing.T) {
	s := jarTable(t, srd521.FireballSpell)
	own, hp, maxHP := s.sheet(), s.myHP(), s.maxHP()
	things, worn := s.carries(false), s.carries(true)

	// It resists, and is safe from the caster for a day.
	has(t, s.possesses("Bram", 20), "Bram: succeeds on its Charisma saving throw and resists you")
	s.refused(castIntent(possess, 0), "Bram resisted you. You can try to possess them again in 24 hours")
	s.passes(day - 60)
	s.here("Spy", 30, "Bram")
	s.refused(castIntent(possess, 0), "Bram resisted you.")
	s.passes(60)
	s.here("Spy", 30, "Bram")

	p := s.previewIntent(castIntent(possess, 0))
	if !containsCost(p.Costs, "action", 1) || len(p.Targets) != 1 {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "It makes a Charisma saving throw")
	has(t, s.possesses("Bram", 1), "Bram: fails its Charisma saving throw. Your soul is in its body, and its own soul is trapped in the container")
	sheet := s.sheet()
	if s.myHP() != 27 || s.maxHP() != 27 || sheet.Abilities["dexterity"].Score != 15 || sheet.Abilities["intelligence"].Score != own.Abilities["intelligence"].Score || sheet.ClimbSpeed != 30 {
		t.Fatalf("%d of %d Hit Points, %+v", s.myHP(), s.maxHP(), sheet.Abilities)
	}
	if got := s.carries(false); slices.Equal(got, things) || !slices.Contains(got, "Shortsword") || !slices.Contains(got, "Hand Crossbow") {
		t.Fatalf("carries %v, had %v", got, things)
	}
	if s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive AND location_id IS NULL`, s.names["Bram"]) != 1 {
		t.Fatal("Bram still walks about")
	}
	has(t, s.shownMagic(magicJar), "you are in the body of Bram", "the container is in", "your own body lies in")
	s.mustTell("is in the body of Bram (npc_id " + s.names["Bram"].String() + ")")
	s.mustTell("Don't have Bram act or speak")
	if s.lists(possess) || s.lists(toOwnBody) || !s.lists(toJar) || !s.lists(takeJar) || s.lists(leaveJar) {
		t.Fatalf("%+v", s.sheet().Spellcasting.Spells)
	}
	s.component(srd521.SoulGemID, srd521.SoulGemMinGP)
	s.refused(castIntent(magicJar, 6), "Your soul has left your body already. Go back to it first.")
	if p := s.previewIntent(castIntent(srd521.FireballSpell, 3)); strings.Contains(p.Reason, "body") {
		t.Fatalf("%+v", p)
	}

	// Nobody can use Bram for a fight while his soul is in the gem.
	_, err := game.NewStoryService(testPool).StageFight(t.Context(), s.campaign, s.actor, tools.FightPlan{Foes: []tools.PlannedFoe{{NPCID: s.names["Bram"], StatBlock: "spy"}}, DistanceFeet: 20, Light: "bright"})
	if err == nil || !strings.Contains(err.Error(), "in the container of Magic Jar") {
		t.Fatalf("Bram fights: %v", err)
	}

	// The container goes along or stays, and only from near it the soul gets back in.
	home := s.jar().Location
	far := s.place("Far Hill", "wilds")
	s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, s.actor, far)
	s.refused(castIntent(toJar, 0), "The container is in "+s.jar().Jar.Where+", more than 100 feet from you.")
	if s.lists(takeJar) {
		t.Fatal("takes a container that isn't here")
	}
	s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, s.actor, home)
	has(t, s.follow(takeJar), "you take the container with you")
	s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, s.actor, far)
	has(t, s.shownMagic(magicJar), "you have the container with you")
	has(t, s.follow(leaveJar), "you leave the container in Far Hill")
	has(t, s.follow(takeJar), "you take the container with you")

	// Bram has his body back with what the caster left of it, where that is. What the caster
	// picked up as Bram stays with him.
	s.exec(`UPDATE player_characters SET hp=9 WHERE id=$1`, s.actor)
	s.item("Lucky Pebble", `{}`, false)
	p = s.previewIntent(castIntent(toJar, 0))
	if !containsCost(p.Costs, "magic-action", 1) {
		t.Fatalf("%+v", p.Costs)
	}
	has(t, s.follow(toJar), "your soul is in the container again. Bram has their body back", "With that body stays what you picked up: Lucky Pebble")
	if s.hp(s.names["Bram"]) != 9 || s.whereabouts("Bram") != "me at Far Hill, Bram at Far Hill" || s.dead("Bram") {
		t.Fatalf("Bram has %d Hit Points: %s", s.hp(s.names["Bram"]), s.whereabouts("Bram"))
	}
	if s.myHP() != hp || s.maxHP() != maxHP || !slices.Equal(s.carries(false), things) || !slices.Equal(s.carries(true), worn) {
		t.Fatalf("%d of %d Hit Points (had %d of %d), carries %v, wears %v; had %v and %v", s.myHP(), s.maxHP(), hp, maxHP, s.carries(false), s.carries(true), things, worn)
	}
	if back := s.sheet(); back.Abilities["dexterity"].Score != own.Abilities["dexterity"].Score || back.Defenses["armor-class"].Value != own.Defenses["armor-class"].Value {
		t.Fatalf("%+v", back.Abilities)
	}
	s.refused(castIntent(toOwnBody, 0), "Your own body lies in "+s.jar().Place+", more than 100 feet from the container.")
}

// A host rests with its own Hit Points and Hit Point Dice, and what a Polymorph did to it is
// over when the soul leaves (#1900, #1902).
func TestIntegrationMagicJarRestsAndChangesShape(t *testing.T) {
	s := jarTable(t, srd521.PolymorphSpell)
	s.possesses("Bram", 1)
	s.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, s.actor)
	s.featureTable.act(srd521.LongRest, "", uuid.Nil)
	dice := s.sheet().Resources[slices.IndexFunc(s.sheet().Resources, func(r srd521.Resource) bool { return r.ID == "hit-dice" })]
	if s.myHP() != 27 || s.maxHP() != 27 || dice.Label != "Hit Dice of Bram (d8)" || dice.Maximum != 6 {
		t.Fatalf("%d of %d Hit Points, %+v", s.myHP(), s.maxHP(), dice)
	}
	s.exec(`UPDATE player_characters SET hp=20 WHERE id=$1`, s.actor)
	// The own focus is with the own body.
	s.exec(`UPDATE items SET rarity='common' WHERE id=$1`, s.item("Orb", `{"srd521_id":"arcane-focus-orb"}`, true))
	has(t, s.becomes("ape", "New Wizard (self)"), "becomes an Ape")
	if s.sheet().TemporaryHP != 19 {
		t.Fatalf("%+v", s.sheet().TemporaryHP)
	}
	out, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Magic Jar", Reason: "The gem breaks."})
	s.must(err)
	has(t, out["then"].(string), "Bram is back in their own body.", "is back in their own body")
	sheet := s.sheet()
	if s.hp(s.names["Bram"]) != 20 || s.myHP() != s.maxHP()-3 || sheet.TemporaryHP != 0 || sheet.Concentration != nil || sheet.Size != "medium" {
		t.Fatalf("Bram has %d Hit Points, the caster %d of %d: %+v", s.hp(s.names["Bram"]), s.myHP(), s.maxHP(), sheet)
	}
}

// If the host's body dies, the caster has to succeed on a Charisma save to get back into the
// container, or dies as well (#1901).
func TestIntegrationMagicJarHostDies(t *testing.T) {
	in := func(t *testing.T) sceneTable {
		s := jarTable(t)
		s.possesses("Bram", 1)
		s.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, s.actor)
		s.meets("Tam")
		s.against(5, map[string]string{"Tam": "bandit"})
		return s
	}
	// until ends turns with this die until the fight is over.
	until := func(s sceneTable, face int) string {
		s.t.Helper()
		told := ""
		for range 6 {
			if s.encounter().Status != "active" {
				return told
			}
			told = s.all(face)
		}
		s.t.Fatalf("the fight goes on: %s", told)
		return ""
	}
	t.Run("the soul gets back", func(t *testing.T) {
		s := in(t)
		told := until(s, 20)
		has(t, told, "the body of Bram dies", "'s Charisma saving throw against Magic Jar:", "succeeds", "'s soul is in the container again. Bram is dead")
		if !s.dead("Bram") || s.dead("me") || s.myHP() != s.maxHP()-3 || s.jar().Jar.Host != uuid.Nil {
			t.Fatalf("%d Hit Points, %+v", s.myHP(), s.jar())
		}
		s.refused(castIntent(possess, 0), "No Humanoid you know of")
		has(t, s.follow(toOwnBody), "is back in their own body")
	})
	t.Run("the soul is lost", func(t *testing.T) {
		s := in(t)
		// A Critical Hit, after which Improve Fate isn't offered, and still no save.
		s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_story_magic,0,dc}','40') WHERE id=$1`, s.actor)
		has(t, until(s, 20), "the body of Bram dies", "against DC 40 fails", "Bram is dead", "'s soul finds no way back")
		if !s.dead("Bram") || !s.dead("me") || s.myHP() != 0 || len(s.storyMagic()) != 0 || s.maxHP() == 27 {
			t.Fatalf("%d of %d Hit Points, %+v", s.myHP(), s.maxHP(), s.storyMagic())
		}
	})
	t.Run("the container is far away", func(t *testing.T) {
		s := in(t)
		s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_story_magic,0,jar,at}',to_jsonb($2::text)) WHERE id=$1`, s.actor, s.place("Far Hill", "wilds"))
		has(t, until(s, 20), "The container is more than 100 feet away.", "'s soul finds no way back")
		if !s.dead("me") {
			t.Fatal("alive")
		}
	})
}

// In a fight the caster goes back to the container as a Magic action, and is out of it
// (#1901).
func TestIntegrationMagicJarLeavesAHostInAFight(t *testing.T) {
	s := jarTable(t)
	s.possesses("Bram", 1)
	s.meets("Tam")
	s.against(60, map[string]string{"Tam": "bandit"})
	if s.lists(takeJar) || !s.lists(toJar) {
		t.Fatal("the container changes hands in a fight")
	}
	s.refused(castIntent(takeJar, 0), "That waits until the fight is over.")
	hp := s.myHP()
	has(t, s.follow(toJar), "your soul is in the container again. Bram has their body back")
	if e := s.encounter(); e.Status == "active" || !e.Departed {
		t.Fatalf("%s", e.Status)
	}
	if s.hp(s.names["Bram"]) != hp || s.myHP() != s.maxHP()-3 || s.dead("Bram") {
		t.Fatalf("Bram has %d of %d, the caster %d of %d", s.hp(s.names["Bram"]), hp, s.myHP(), s.maxHP())
	}
}

// When the spell ends, each soul goes back to its own body near the container, or dies
// (#1902).
func TestIntegrationMagicJarEnds(t *testing.T) {
	t.Run("dispelled at home", func(t *testing.T) {
		s := jarTable(t, srd521.DispelMagicLow)
		s.possesses("Bram", 1)
		has(t, s.dispels(6, srd521.MagicJarLabel, 20), "ends")
		if s.dead("me") || s.dead("Bram") || len(s.storyMagic()) != 0 || s.myHP() != s.maxHP()-3 || s.hp(s.names["Bram"]) != 27 {
			t.Fatalf("%d of %d, Bram %d", s.myHP(), s.maxHP(), s.hp(s.names["Bram"]))
		}
	})
	t.Run("broken far from home", func(t *testing.T) {
		s := jarTable(t)
		s.possesses("Bram", 1)
		s.follow(takeJar)
		s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, s.actor, s.place("Far Hill", "wilds"))
		out, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Magic Jar", Reason: "The gem falls and breaks."})
		s.must(err)
		has(t, out["then"].(string), "Bram is back in their own body.", "'s soul finds no way back to a living body")
		if !s.dead("me") || s.dead("Bram") || strings.Contains(s.whereabouts(), "Far Hill") || !strings.Contains(s.whereabouts("Bram"), "Bram at Far Hill") {
			t.Fatal(s.whereabouts("Bram"))
		}
	})
	t.Run("the own body is killed", func(t *testing.T) {
		s := jarTable(t)
		s.storyEnds("Magic Jar", "body", "The guards find it and stab it.")
		if s.dead("me") || !s.jar().Jar.Lost {
			t.Fatal("the soul didn't stay in the container")
		}
		s.mustTell("Their own body is dead, so they die when the spell ends")
		s.refused(castIntent(toOwnBody, 0), "Your own body is dead.")
		s.possesses("Bram", 1)
		out, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Magic Jar", Reason: "The gem breaks."})
		s.must(err)
		has(t, out["then"].(string), "Bram is back in their own body.", "'s soul finds no way back to a living body")
		if !s.dead("me") || s.dead("Bram") {
			t.Fatal("alive")
		}
	})
}

// A Magic Circle keeps a soul out, and Edda gives no body under a condition (#1899).
func TestIntegrationMagicJarWards(t *testing.T) {
	s := travelTable(t, "wizard", magicJar, srd521.MagicCircleSpell)
	s.component(srd521.SoulGemID, srd521.SoulGemMinGP)
	s.component(srd521.SilverPowderID, 100)
	s.here("Spy", 5, "Bram")
	s.wall(srd521.MagicCircleSpell+":"+srd521.CircleKeepsOut, 3, game.SceneAnswers{"kinds": {"undead"}, "who": {"Bram"}})
	s.trip(magicJar, 6, nil)
	s.here("Spy", 30, "Bram")
	s.refused(castIntent(possess, 0), "A Magic Circle wards Bram against possession.")
	s.passes(3600)
	s.here("Spy", 30, "Bram")
	s.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_conditions}','{"prone":true}') WHERE id=$1`, s.names["Bram"])
	s.refused(castIntent(possess, 0), "Bram is under a condition, and Edda can't play a body that is.")
	s.exec(`UPDATE npcs SET properties=properties-'srd521_conditions' WHERE id=$1`, s.names["Bram"])
	has(t, s.possesses("Bram", 1), "Your soul is in its body")
}
