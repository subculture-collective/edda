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

// all ends the caster's turn, and whatever a creature then rolls shows this face on a d20
// and the highest on every other die.
func (s sceneTable) all(face int) string {
	s.t.Helper()
	return s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), face).Narrative
}

// The fight's preview says how a creature closes in, what it attacks with and what of its
// stat block the fight leaves out.
func TestIntegrationCreaturePreview(t *testing.T) {
	f := newRuledTable(t)
	id := f.creature("Ember")
	f.disclose("Ember")
	f.admit("red-dragon-wyrmling", id, 30, "none")
	grub := f.creature("Grub")
	f.disclose("Grub")
	f.admit("ogre", grub, 30, "none")
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart, EntryID: f.weapon.String()})
	text := strings.Join(p.Options, "\n")
	has(t, text, "Ember: Red Dragon Wyrmling AC 17; initiative +2; speed 30 feet", "Rend. Melee Attack Roll: +6", "Edda does not play: Fire Breath.", "Grub: Ogre AC 11; initiative -1; speed 40 feet")
	if strings.Count(text, "Edda does not play") != 1 || strings.Count(text, "Javelin. Melee or Ranged") != 1 {
		t.Fatal(text)
	}
}

// A Bugbear Warrior grabs its target and then strikes what it holds with Advantage.
func TestIntegrationBugbearHoldsAndStrikes(t *testing.T) {
	s := shapeTable(t, "bugbear-warrior", 10)
	has(t, s.all(15), "Grab: hit (d20 15 + 4 = 19), 14 bludgeoning damage. New Wizard is Grappled (escape DC 12).")
	if !s.actor2(s.actor).Has(srd521.ConditionGrappled) {
		t.Fatalf("%+v", s.actor2(s.actor))
	}
	has(t, s.all(15), "Light Hammer: hit (d20 15 + 4 = 19), 14 bludgeoning damage. Advantage (it holds the target)")
}

// An Assassin's sword poisons until the start of its next turn, and its poison counts
// apart from the blade.
func TestIntegrationAssassinPoisons(t *testing.T) {
	s := shapeTable(t, "assassin", 5)
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	has(t, s.ends(15, 1, 1, 1, 1, 1, 1, 1, 1), "Shortsword: hit (d20 15 + 7 = 22), 10 damage total (5 piercing + 5 poison rolled). New Wizard is Poisoned until the start of the Assassin's next turn.")
	if !s.actor2(s.actor).Has(srd521.ConditionPoisoned) {
		t.Fatalf("%+v", s.actor2(s.actor))
	}
	s.misses()
	if s.actor2(s.actor).Has(srd521.ConditionPoisoned) {
		t.Fatalf("still poisoned: %+v", s.actor2(s.actor))
	}
}

// A Specter's Life Drain lowers the Hit Point maximum by the damage taken, and a Long Rest
// gives it back.
func TestIntegrationSpecterDrainsLife(t *testing.T) {
	s := shapeTable(t, "specter", 5)
	full := s.number(`SELECT max_hp FROM player_characters WHERE id=$1`, s.actor)
	has(t, s.all(15), "Life Drain: hit (d20 15 + 4 = 19), 12 necrotic damage.", "Hit Point maximum reduced by 12")
	if got := s.number(`SELECT max_hp FROM player_characters WHERE id=$1`, s.actor); got != full-12 {
		t.Fatalf("the maximum went from %d to %d", full, got)
	}
}

// An Ogre Zombie can stay up at 1 Hit Point like any Zombie.
func TestIntegrationOgreZombieStaysUp(t *testing.T) {
	s := shapeTable(t, "ogre-zombie", 30, srd521.FireBoltSpell)
	s.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, s.names["Foe"])
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.names["Foe"], 5); return nil })
	r := s.roll(s.request(s.previewIntent(castIntent(srd521.FireBoltSpell, 0)), s.names["Foe"]), 15, 1, 1, 1, 1, 20)
	if s.hp(s.names["Foe"]) != 1 {
		t.Fatal(r.Narrative)
	}
}

// Two Hobgoblin Warriors beside one target have Advantage from each other.
func TestIntegrationHobgoblinsFightTogether(t *testing.T) {
	s := travelTable(t, "wizard")
	s.meets("Grib", "Snag")
	s.against(5, map[string]string{"Grib": "hobgoblin-warrior", "Snag": "hobgoblin-warrior"})
	has(t, s.all(2), "Snag: Longsword: miss (d20 2 + 3 = 5), 0 slashing damage. Advantage (Pack Tactics)", "Grib: Longsword: miss (d20 2 + 3 = 5), 0 slashing damage. Advantage (Pack Tactics)")
}
