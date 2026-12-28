//go:build integration

package handlers_test

import (
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// A Dust of Disappearance hides whoever is within 10 feet, friend and foe, each until they
// attack, deal damage or cast a spell.
func TestIntegrationDustOfDisappearance(t *testing.T) {
	s := storyMagicTable(t, "fighter")
	s.meets("Fang", "Rex", "Bram")
	s.befriends(map[string]string{"Bram": "wolf"})
	s.against(10, map[string]string{"Fang": "wolf", "Rex": "wolf"})
	s.moveTo("Rex", 20)
	s.sturdy("Fang", "Rex", "Bram")
	dust := s.holdsWonder(srd521.VanishingDustID, 0, false)
	got := s.strikes(srd521.VanishingDustID, dust, 0, 3)
	has(t, got, "Fang: is Invisible for 8 minutes, or until it makes an attack roll, deals damage or casts a spell", "Bram: is Invisible", "New Fighter: is Invisible")
	if strings.Contains(got, "Rex") || !s.suffers("Fang", srd521.ConditionInvisible) || !s.suffers("Bram", srd521.ConditionInvisible) || s.suffers("Rex", srd521.ConditionInvisible) {
		t.Fatalf("invisible are %s", got)
	}
	if left, _, _ := s.itemState(dust); left != 0 {
		t.Fatalf("%d uses are left", left)
	}
	has(t, s.shownMagic("spell-invisible"), "Invisible")
	has(t, s.round(3), "target is Invisible", "attacker is Invisible")
	if s.suffers("Fang", srd521.ConditionInvisible) || s.suffers("Bram", srd521.ConditionInvisible) {
		t.Fatal("an attack leaves its attacker Invisible")
	}
	s.moveTo("Fang", 5)
	s.featureTable.act(combat.EncounterUnarmed, "damage", s.names["Fang"], 2, 2)
	if got := s.shownMagic("spell-invisible"); got != "" {
		t.Fatalf("after the attack the character is still %s", got)
	}
}

// A Dust of Sneezing and Choking passes for it, and leaves everyone within 30 feet choking:
// who fails six more saves dies, and who succeeds breathes again.
func TestIntegrationDustOfSneezing(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.meets("Fang", "Bones")
	s.against(30, map[string]string{"Fang": "wolf", "Bones": "skeleton"})
	s.sturdy("Fang", "Bones")
	_, properties := srd521.FalseDust()
	throws := func(s sceneTable) *game.ActionPreview {
		dust := s.magic("Dust of Disappearance", "misc", "uncommon", string(s.encode(properties)))
		p := s.previewIntent(chargeIntent(srd521.VanishingDustID, dust, 0))
		if text := fmt.Sprint(p.Options); !p.Available || strings.Contains(text, "chok") {
			t.Fatalf("the dust says %q %s", p.Reason, text)
		}
		return p
	}
	hit := func(s sceneTable, faces ...int) string {
		p := throws(s)
		return outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID), faces...)))
	}
	has(t, hit(s, 1, 20), "Bones: succeeds on the Constitution save automatically (Undead): no effect", "New Wizard: succeeds on the Constitution save: no effect",
		"Fang: fails the Constitution save: it sneezes and chokes. It is Incapacitated, and at the end of each of its turns it saves again or gains 1 Exhaustion level")
	for level := range 5 {
		has(t, s.ends(1, 1), fmt.Sprintf("Fang fails the repeated Constitution save and goes on choking: Exhaustion level %d from suffocating.", level+1))
	}
	// Five levels take 10 off: 14 + 1 isn't enough any more.
	has(t, s.ends(1, 14), "Fang fails the repeated Constitution save and chokes to death.")
	if s.hp(s.names["Fang"]) != 0 {
		t.Fatalf("Fang has %d Hit Points", s.hp(s.names["Fang"]))
	}

	// A creature that saves breathes again at once.
	s = storyMagicTable(t, "wizard")
	s.meets("Fang")
	s.against(30, map[string]string{"Fang": "wolf"})
	hit(s, 1, 20)
	has(t, s.ends(1), "Exhaustion level 1 from suffocating")
	has(t, s.ends(20), "Fang succeeds on the repeated Constitution save and gets its breath back.")
	if s.suffers("Fang", srd521.ConditionIncapacitated) {
		t.Fatal("Fang is still Incapacitated")
	}
}

// Where no turns are tracked, the dust runs its course at once, for everyone near.
func TestIntegrationDustOfSneezingAtOnce(t *testing.T) {
	throws := func(face int) (sceneTable, string) {
		s := storyMagicTable(t, "wizard")
		s.meets("Fang", "Rex")
		s.near(20, "Fang", "Rex")
		_, properties := srd521.FalseDust()
		dust := s.magic("Dust of Disappearance", "misc", "uncommon", string(s.encode(properties)))
		throw := chargeIntent(srd521.VanishingDustID, dust, 0)
		// The dust seems to reach 10 feet, so nobody else is in it.
		s.must(s.answer(s.shown(throw).SceneForm, game.SceneAnswers{"inside": {}}))
		p := s.previewIntent(throw)
		return s, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(p, p.Targets[0].ID), face)))
	}
	s, got := throws(1)
	has(t, got, "New Wizard: fails the Constitution save: it chokes to death after about 36 seconds", "Fang: succeeds on the Constitution save automatically (Undead)", "Rex:")
	if s.word(`SELECT stats#>>'{srd521_death_saves,dead}' FROM player_characters WHERE id=$1`, s.actor) != "true" {
		t.Fatal("the wizard lives")
	}
	if s, got = throws(20); s.sheet().Exhaustion != 0 {
		t.Fatalf("the wizard has %d Exhaustion levels", s.sheet().Exhaustion)
	}
	has(t, got, "New Wizard: succeeds on the Constitution save: no effect")
}

// The character breathes again in a fight, and a fight that ends while somebody still
// chokes plays the rest of it at once.
func TestIntegrationDustOutlastsTheFight(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.meets("Fang", "Bram")
	s.befriends(map[string]string{"Bram": "wolf"})
	s.against(30, map[string]string{"Fang": "wolf"})
	s.sturdy("Bram")
	s.moveTo("Bram", 35)
	_, properties := srd521.FalseDust()
	dust := s.magic("Dust of Disappearance", "misc", "uncommon", string(s.encode(properties)))
	p := s.previewIntent(chargeIntent(srd521.VanishingDustID, dust, 0))
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(p, p.Targets[0].ID), 1))), "Fang: fails", "New Wizard: fails")
	has(t, s.round(12), "New Wizard fails the repeated Constitution save and goes on choking: Exhaustion level 1 from suffocating.", "encounter active")
	if s.sheet().Exhaustion != 1 {
		t.Fatalf("the wizard has %d Exhaustion levels", s.sheet().Exhaustion)
	}
	// Bram's bite ends the fight, and the wizard doesn't get air in time.
	has(t, s.round(12), "Exhaustion level 2 from suffocating. New Wizard still chokes: it chokes to death after about 24 seconds.", "encounter completed")
	if s.sheet().Exhaustion != 6 {
		t.Fatalf("the wizard has %d Exhaustion levels", s.sheet().Exhaustion)
	}
}
