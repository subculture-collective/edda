//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const fingerOfDeath = srd521.FingerOfDeathSpell

// named finds a creature that a spell made.
func (s sceneTable) named(name string) uuid.UUID {
	s.t.Helper()
	id := uuid.MustParse(s.word(`SELECT id::text FROM npcs WHERE campaign_id=(SELECT campaign_id FROM player_characters WHERE id=$1) AND name=$2`, s.actor, name))
	s.names[name] = id
	return id
}

// A Humanoid that Finger of Death kills rises at the start of the caster's next turn as
// a Zombie on the caster's side (#1323). A spoken order costs nothing.
func TestIntegrationFingerOfDeathRaisesAZombie(t *testing.T) {
	s := travelTable(t, "wizard", fingerOfDeath)
	s.meets("Rex")
	s.against(20, map[string]string{"Bram": srd521.FoePriestAcolyte, "Rex": "brown-bear"})
	s.sturdy("Rex")
	order := func(what string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: fingerOfDeath + ":" + what}
	}
	s.refused(order("attack"), "No creature you made with Finger of Death is in this encounter within 60 feet of you.")
	has(t, s.takesHold(castIntent(fingerOfDeath, 7), "Bram", 1, 1, 1, 1, 1, 1, 1, 1), "Bram: fails the Constitution save: takes 37 necrotic damage", "it rises as your Zombie at the start of your next turn")
	if len(s.encounter().Allies()) != 0 {
		t.Fatal("it rises at once")
	}
	has(t, s.passesTurn(), "Bram rises as a Zombie with 15 Hit Points and follows your spoken orders.")
	zombie := s.named("Bram (Zombie)")
	e := s.encounter()
	if e.Actors[e.Turn+1].ID != zombie || e.DistanceTo(zombie) != 20 || s.hp(s.names["Bram"]) != 0 {
		t.Fatalf("%+v", e.Actors)
	}
	has(t, s.undead(), "Bram (Zombie)")
	has(t, s.tells(), "raised undead that obey it and fight on its side: Bram (Zombie) (for good)")

	p := s.previewIntent(order("attack"))
	if !p.Available || s.costs(p) != "" {
		t.Fatalf("%+v", p)
	}
	has(t, s.featureTable.act(order("attack").Kind, order("attack").EntryID, uuid.Nil).Narrative, "You order Bram (Zombie): until the task is done, each goes to the nearest foe and attacks it on each of its turns.")
	if !s.encounter().Budget.BonusAction {
		t.Fatal("the order took the Bonus Action")
	}
	has(t, s.passesTurn(), "Bram (Zombie) attacks Rex: Slam")

	// A bear is no Humanoid.
	s.refill()
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Rex"], 10); return nil })
	s.exec(`UPDATE npcs SET hp=10 WHERE id=$1`, s.names["Rex"])
	if told := s.takesHold(castIntent(fingerOfDeath, 7), "Rex", 1, 1, 1, 1, 1, 1, 1, 1); strings.Contains(told, "rises") {
		t.Fatal(told)
	}
	if s.encounter().Status == "active" || s.number(`SELECT count(*) FROM npcs WHERE name LIKE '%(Zombie)'`) != 1 {
		t.Fatal("the bear rose")
	}
}

// Outside a fight, and when its victim was the last foe, the Zombie rises at once. It
// obeys for good, joins the next fight, and leaves no body behind.
func TestIntegrationFingerOfDeathZombieStays(t *testing.T) {
	s := travelTable(t, "wizard", fingerOfDeath)
	s.against(20, map[string]string{"Bram": srd521.FoePriestAcolyte})
	p := s.previewIntent(castIntent(fingerOfDeath, 7))
	has(t, s.roll(s.request(p, p.Targets[0].ID), 1, 1, 1, 1, 1, 1, 1, 1).Narrative, "Bram rises as a Zombie with 15 Hit Points and follows your spoken orders.")
	if s.encounter().Status == "active" {
		t.Fatal("the fight goes on")
	}
	s.named("Bram (Zombie)")
	if cause := s.word(`SELECT properties#>>'{srd521_death,cause}' FROM npcs WHERE id=$1`, s.names["Bram"]); cause != srd521.DeathRisen {
		t.Fatalf("Bram died of %q", cause)
	}
	s.passes(3 * 24 * 3600)
	has(t, s.tells(), "Bram (Zombie) (for good)")
	s.meets("Rex")
	s.against(20, map[string]string{"Rex": "brown-bear"})
	if allies := s.encounter().Allies(); len(allies) != 1 || allies[0].Name != "Bram (Zombie)" {
		t.Fatalf("%+v", allies)
	}
}

// So does a creature that a Finger of Death in a Glyph of Warding kills.
func TestIntegrationGlyphRaisesAZombie(t *testing.T) {
	s := wardTable(t, srd521.GlyphSpell, fingerOfDeath)
	s.ward(srd521.GlyphSpell+":"+srd521.StoredGlyph, 7, game.SceneAnswers{"spell": {fingerOfDeath + "::7"}})
	s.exec(`UPDATE npcs SET hp=30 WHERE id=$1`, s.names["Bram"])
	out, err := s.springs(tools.WardSpring{Spell: "Glyph of Warding", Creatures: []tools.WardedCreature{{NPCID: s.names["Bram"], StatBlock: "Guard"}}}, 1, 1, 1, 1, 1, 1, 1, 1)
	s.must(err)
	has(t, out, "takes 37 Necrotic damage. It dies. It rises as a Zombie that follows the caster.")
	s.named("Bram (Zombie)")
	s.mustTell("Bram (Zombie) (for good)")
}
