//go:build integration

package handlers_test

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// here has the storyteller say that a creature with this stat block is here.
func (s sceneTable) here(block string, feet int, name string) {
	s.t.Helper()
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {name}, "distance_feet": {strconv.Itoa(feet)}, s.block(name): {block}}))
}

// against has creatures join a fight, each as the foe that slugs name. Every die shows
// 2 until the caster's first turn. It returns what is told.
func (s sceneTable) against(feet int, slugs map[string]string) string {
	s.t.Helper()
	first := uuid.Nil
	// The fight's order depends on who is asked for first: by name, the last one leads.
	for _, name := range slices.Sorted(maps.Keys(slugs)) {
		s.disclose(name)
		s.admit(slugs[name], s.names[name], feet, "none")
		first = s.names[name]
	}
	return s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), first), 2).Narrative
}

// feet is how far a creature of the fight is from the caster.
func (s sceneTable) feet(name string) int {
	s.t.Helper()
	return s.encounter().DistanceTo(s.names[name])
}

// within names who is inside the caster's only barrier.
func (s sceneTable) within() string {
	s.t.Helper()
	for _, m := range s.storyMagic() {
		if m.Barrier != nil {
			out := []string{}
			for _, one := range m.Barrier.Inside {
				out = append(out, one.Name)
			}
			return strings.Join(out, ", ")
		}
	}
	return "no barrier"
}

// steps has the caster move 5 feet this many times, and returns what is told of the
// last step.
func (s sceneTable) steps(kind string, times int) (told string) {
	s.t.Helper()
	for range times {
		told = s.featureTable.act(kind, "", uuid.Nil).Narrative
	}
	return told
}

// A Magic Circle keeps an undead creature out unless it teleports in and saves, and
// gives it Disadvantage on attacks against whoever is inside.
func TestIntegrationMagicCircleKeepsOut(t *testing.T) {
	s := travelTable(t, "wizard", srd521.MagicCircleSpell)
	s.component(srd521.SilverPowderID, 100)
	entry := srd521.MagicCircleSpell + ":" + srd521.CircleKeepsOut
	s.here("Wight", 20, "Bram")
	s.refused(castIntent(entry, 3), "Say what you want to do with Magic Circle")
	has(t, s.wall(entry, 4, game.SceneAnswers{"kinds": {"undead", "fey"}, "who": {"me"}}), "Glowing runes", "can't willingly enter it")
	if left := s.number(`SELECT COALESCE(sum(quantity),0) FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.SilverPowderID); left != 0 {
		t.Fatalf("%d heaps of silver left", left)
	}
	me := s.within()
	s.mustTell("Undead")
	s.mustTell("Inside it: " + me + ". Call harm_wall when one of those creatures tries to pass it by teleportation")

	circle := tools.WallHarm{Spell: "Magic Circle", Creatures: s.warded("Bram")}
	jump := circle
	jump.Teleports = true
	s.wontHarm(tools.WallHarm{Spell: "Magic Circle", Damage: 50, DamageType: "force"}, "nothing damages the Magic Circle")
	has(t, s.harmed(circle), "Bram can't pass: the Magic Circle stops it.")
	has(t, s.harmed(jump, 1), "Bram fails the Charisma save", "the Magic Circle stops it.")
	has(t, s.harmed(jump, 20), "Bram succeeds on the Charisma save", "goes into the circle.")
	has(t, s.harmed(circle), "Bram leaves the circle.")
	if s.within() != me {
		t.Fatalf("inside: %q", s.within())
	}

	s.against(20, map[string]string{"Bram": "wight"})
	s.ends(1, 1, 1, 1)
	s.steps(combat.EncounterRetreat, 3)
	if s.within() != "" || s.feet("Bram") != 35 {
		t.Fatalf("inside: %q, %d feet away", s.within(), s.feet("Bram"))
	}
	s.ends(1, 1)
}

// Cast in reverse, a Magic Circle holds a Mummy, which can't frighten anybody outside.
func TestIntegrationMagicCircleKeepsIn(t *testing.T) {
	s := travelTable(t, "wizard", srd521.MagicCircleSpell)
	s.component(srd521.SilverPowderID, 100)
	s.here("Mummy", 20, "Bram")
	has(t, s.wall(srd521.MagicCircleSpell+":"+srd521.CircleKeepsIn, 3, game.SceneAnswers{"kinds": {"undead"}, "who": {"Bram"}}), "can't willingly leave it")
	s.mustTell("Inside it: Bram.")
	has(t, s.harmed(tools.WallHarm{Spell: "Magic Circle", Creatures: s.warded("Bram")}), "Bram can't pass")
	s.against(20, map[string]string{"Bram": "mummy"})
	has(t, s.ends(), "The Magic Circle holds Bram back.", "Magic Circle keeps it from frightening you")
	if s.feet("Bram") != 10 || s.within() != "Bram" {
		t.Fatalf("inside: %q, %d feet away", s.within(), s.feet("Bram"))
	}
}

// An Antilife Shell keeps a wolf off until its caster presses it against the wolf.
func TestIntegrationAntilifeShell(t *testing.T) {
	s := travelTable(t, "druid", srd521.AntilifeShellSpell)
	// The wolf goes first, and runs 40 feet.
	s.against(60, map[string]string{"Bram": "wolf"})
	has(t, outcomes(s.trip(srd521.AntilifeShellSpell, 5, nil)), "An aura reaches 10 feet from the caster")
	has(t, s.ends(), "The Antilife Shell holds Bram back.")
	if s.feet("Bram") != 15 || s.concentrationOf() == nil {
		t.Fatalf("%d feet away, concentration %v", s.feet("Bram"), s.concentrationOf())
	}
	has(t, s.steps(combat.EncounterApproach, 1), "The Antilife Shell is pressed against a creature that it stops, and the spell ends.")
	s.ends(1)
	if s.within() != "no barrier" || s.concentrationOf() != nil || s.feet("Bram") != 5 {
		t.Fatalf("inside: %q, %d feet away", s.within(), s.feet("Bram"))
	}
}

// A Globe of Invulnerability stops a foe's spell from outside, and the caster's own
// once the caster is outside. A spell of a higher level passes.
func TestIntegrationGlobeOfInvulnerability(t *testing.T) {
	s := travelTable(t, "wizard", srd521.GlobeSpell, srd521.FireBoltSpell, srd521.MagicMissileSpell)
	s.meets("Bones")
	has(t, outcomes(s.trip(srd521.GlobeSpell, 6, nil)), "A spell of level 5 or lower")
	// Both foes act before the caster.
	has(t, s.against(30, map[string]string{"Bram": "cultist-fanatic", "Bones": "wolf"}), "Bram casts Hold Person at you, and the Globe of Invulnerability stops it.")
	if s.feet("Bones") != 5 {
		t.Fatalf("Bones is %d feet away", s.feet("Bones"))
	}
	// The wolf is inside now, and stays there as the caster walks out.
	s.featureTable.act(combat.EncounterRetreat, "", s.names["Bones"], 1)
	for range 2 {
		s.featureTable.act(combat.EncounterRetreat, "", s.names["Bones"])
	}
	bolt := s.previewIntent(castIntent(srd521.FireBoltSpell, 0))
	if !bolt.Available || len(bolt.Targets) != 1 || bolt.Targets[0].ID != s.names["Bram"] {
		t.Fatalf("Fire Bolt reaches %+v (%s)", bolt.Targets, bolt.Reason)
	}
	s.refill()
	if missiles := s.previewIntent(castIntent(srd521.MagicMissileSpell, 6)); len(missiles.Targets) != 2 {
		t.Fatalf("Magic Missile reaches %+v (%s)", missiles.Targets, missiles.Reason)
	}
}

// Sanctuary has a foe save before each attack, and ends when its bearer casts or
// attacks.
func TestIntegrationSanctuary(t *testing.T) {
	s := travelTable(t, "cleric", srd521.SanctuarySpell, srd521.SacredFlameSpell)
	s.against(20, map[string]string{"Bram": "wolf"})
	cast := func() string {
		t.Helper()
		s.refill()
		return outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(s.previewIntent(castIntent(srd521.SanctuarySpell, 1)), s.actor))))
	}
	has(t, cast(), "is warded for 1 minute")
	has(t, strings.Join(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}).Options, " "), "must succeed on a Wisdom saving throw (DC ")
	has(t, s.ends(1), "Sanctuary: Wisdom saving throw", "Bram loses its attack.")
	has(t, s.featureTable.act(combat.EncounterRetreat, "", uuid.Nil, 1).Narrative, "spends its Reaction. Sanctuary: ", "loses its attack.")
	has(t, s.ends(20, 1), "Bram can attack you.")
	flame := s.previewIntent(castIntent(srd521.SacredFlameSpell, 0))
	has(t, strings.Join(flame.Options, " "), "This ends the Sanctuary on you.")
	has(t, s.roll(s.request(flame, s.names["Bram"]), 20).Narrative, "Your Sanctuary ends.")
	s.ends(1)
}
