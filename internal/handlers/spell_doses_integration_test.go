//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// doses casts a spell from one of the character's potions or oils, answering what it asks.
func (s sceneTable) doses(item uuid.UUID, entry string, answers game.SceneAnswers, faces ...int) string {
	s.t.Helper()
	intent := chargeIntent(entry, item, 0)
	if answers != nil {
		form := s.shown(intent).SceneForm
		if form == nil {
			s.t.Fatalf("%s asks nothing: %+v", entry, s.shown(intent))
		}
		s.must(s.answer(form, answers))
	}
	p := s.previewIntent(intent)
	if !p.Available || len(p.Targets) == 0 {
		s.t.Fatalf("%s: %q %+v", entry, p.Reason, p)
	}
	result := s.roll(s.request(p, p.Targets[0].ID), faces...)
	playerText(s.t, result.Narrative)
	return result.Narrative
}

// #2357 I33: a potion casts its spell as it is drunk, and somebody who knows no spells gets it
// without Concentration.
func TestIntegrationPotionsThatCastASpell(t *testing.T) {
	s := newSceneTable(t, "fighter", 5, false, nil)
	s.meets("Bram")

	minds := s.potion(srd521.PotionOfMindReadingID, "standard")
	s.exec(`UPDATE items SET quantity=2 WHERE id=$1`, minds)
	p := s.previewIntent(chargeIntent(srd521.DetectThoughtsSpell, minds, 0))
	has(t, strings.Join(p.Options, " "), "Drink the Potion of Mind Reading, which casts Detect Thoughts", "It is used up.", "needs no Concentration", "It lasts 10 minutes.", "save DC 13")
	if len(p.Costs) != 2 || p.Costs[0].ResourceID != "bonus-action" || p.Costs[1].ResourceID != "item:"+minds.String() {
		t.Fatalf("costs: %+v", p.Costs)
	}
	has(t, s.doses(minds, srd521.DetectThoughtsSpell, game.SceneAnswers{"tells": {"Two minds upstairs."}}), "Two minds upstairs.", "The Potion of Mind Reading is used up.")
	if s.quantity(minds) != 1 || s.concentrationOf() != nil {
		t.Fatalf("%d left, concentrating on %+v", s.quantity(minds), s.concentrationOf())
	}
	if left := s.shownMagic(srd521.DetectThoughtsSpell); !strings.Contains(left, "10 minutes left") {
		t.Fatalf("on the sheet: %q", left)
	}
	// Its later uses need no potion.
	has(t, s.told(srd521.DetectThoughtsSpell+":"+srd521.CohortReadThoughtsAgain, 0, game.SceneAnswers{"what": {"Bram"}, "possible": {"yes"}, "tells": {"He is hungry."}}, 3), "He is hungry.")
	if s.quantity(minds) != 1 {
		t.Fatal("reading again drank a potion")
	}
	s.passes(600)
	if left := s.shownMagic(srd521.DetectThoughtsSpell); left != "" {
		t.Fatalf("after 10 minutes: %q", left)
	}

	eye := s.potion(srd521.PotionOfClairvoyanceID, "standard")
	has(t, s.doses(eye, "clairvoyance:seeing", game.SceneAnswers{"what": {"The cellar of this house"}, "possible": {"yes"}, "tells": {"Three men play dice."}}), "Three men play dice.", "The Potion of Clairvoyance is used up.")
	if s.owned(eye) || s.concentrationOf() != nil {
		t.Fatal("the potion is still there, or needs Concentration")
	}
	if left := s.shownMagic(srd521.ClairvoyanceSpell); !strings.Contains(left, "10 minutes left") {
		t.Fatalf("on the sheet: %q", left)
	}
	has(t, s.told(srd521.ClairvoyanceSpell+":"+srd521.ClairvoyanceSwitch, 0, game.SceneAnswers{"tells": {"They argue about the price."}}, 3), "They argue about the price.")
}

// A Potion of Animal Friendship casts the level 3 version: three Beasts, save DC 13.
func TestIntegrationPotionOfAnimalFriendship(t *testing.T) {
	s := newSceneTable(t, "fighter", 5, true, map[string]int{"Bones": 20})
	wolf := s.creature("Fang")
	s.names["Fang"] = wolf
	s.disclose("Fang")
	s.admit("wolf", wolf, 20, "none")
	s.fight(s.names["Bones"])
	potion := s.potion(srd521.PotionOfAnimalFriendshipID, "standard")
	intent := chargeIntent(srd521.AnimalFriendshipSpell, potion, 0)
	p := s.previewIntent(intent)
	has(t, strings.Join(p.Options, " "), "which casts Animal Friendship at level 3", "save DC 13")
	if p.MaxTargets != 3 {
		t.Fatalf("%d targets", p.MaxTargets)
	}
	// The wolf's 11 and +1 miss DC 13.
	request := s.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{wolf}
	s.roll(request, 11)
	if !s.actor2(wolf).Has(srd521.ConditionCharmed) || s.owned(potion) {
		t.Fatalf("the wolf: %+v", s.actor2(wolf).Instances)
	}
	// It was a Bonus Action: the Action is still there.
	if left := s.encounter().Budget; left.BonusAction || !left.Action {
		t.Fatalf("left this turn: %+v", left)
	}
}

// An Oil of Etherealness takes 10 minutes to apply, one vial and one more for each size above
// Medium, and lasts an hour.
func TestIntegrationOilOfEtherealness(t *testing.T) {
	s := newSceneTable(t, "fighter", 5, false, nil)
	oil := s.potion(srd521.OilOfEtherealnessID, "standard")
	intent := chargeIntent(srd521.EtherealnessSpell, oil, 0)
	s.exec(`UPDATE player_characters SET stats=stats||'{"srd521_size":"large"}' WHERE id=$1`, s.actor)
	s.refused(intent, "2 vials")
	s.exec(`UPDATE items SET quantity=3 WHERE id=$1`, oil)
	if p := s.previewIntent(intent); !p.Available || len(p.Costs) != 2 || p.Costs[1].Amount != 2 {
		t.Fatalf("a Large user: %q %+v", p.Reason, p.Costs)
	}
	s.exec(`UPDATE player_characters SET stats=stats||'{"srd521_size":"medium"}' WHERE id=$1`, s.actor)
	before := s.clock()
	has(t, s.doses(oil, srd521.EtherealnessSpell, nil), "Border Ethereal", "The Oil of Etherealness is used up.")
	if s.quantity(oil) != 2 || s.clock()-before != 600 || s.ethereal() == "" {
		t.Fatalf("%d vials left after %d seconds; on the Ethereal Plane: %q", s.quantity(oil), s.clock()-before, s.ethereal())
	}
	if left := s.shownMagic(srd521.EtherealnessSpell); !strings.Contains(left, "1 hour left") {
		t.Fatalf("on the sheet: %q", left)
	}
	s.passes(3600)
	if s.ethereal() != "" {
		t.Fatal("still on the Ethereal Plane after an hour")
	}
}

// An Oil of Slipperiness can be poured instead of worn: a Grease spell for 8 hours.
func TestIntegrationPouredOilOfSlipperiness(t *testing.T) {
	s := newSceneTable(t, "fighter", 5, true, map[string]int{"Bones": 20})
	s.fight(s.names["Bones"])
	oil := s.potion(srd521.OilOfSlipperinessID, "standard")
	intent := chargeIntent(srd521.GreaseSpell, oil, 0)
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(intent).Intent)), game.SceneAnswers{"inside": {"Bones"}}))
	p := s.previewIntent(intent)
	has(t, strings.Join(p.Options, " "), "Pour the Oil of Slipperiness on the ground", "It lasts 8 hours.")
	has(t, s.roll(s.request(p, s.actor), 1).Narrative, "Difficult Terrain, for 8 hours", "The Oil of Slipperiness is used up.")
	e := s.encounter()
	if len(e.Ground) != 1 || !s.actor2(s.names["Bones"]).IsProne() || s.owned(oil) {
		t.Fatalf("ground %+v, Bones %+v", e.Ground, s.actor2(s.names["Bones"]))
	}
	if e.Budget.Action {
		t.Fatal("pouring took no Action")
	}
}
