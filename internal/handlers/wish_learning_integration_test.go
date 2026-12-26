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
)

const wishFeat = wish + ":" + srd521.WishLearning

// feats are the feats that a Wish can reach, by their grant.
func (s sceneTable) feats() map[string]srd521.HeldFeat {
	s.t.Helper()
	pc := s.character()
	held, err := srd521.HeldFeats(pc.Stats, pc.Level)
	s.must(err)
	out := map[string]srd521.HeldFeat{}
	for _, h := range held {
		out[h.Grant] = h
	}
	return out
}

// A Wizard who came to level 20 swaps feats with Wishes (#588).
func TestIntegrationWishLearnsAFeat(t *testing.T) {
	s := newSceneTableOf(t, "human", "", "wizard", 6, false, nil)
	s.hold(srd521.WishSpell)
	s.refused(castIntent(wishFeat, 9), "Say first which of your feats goes, and which one comes.")
	form := s.shown(castIntent(wishFeat, 9)).SceneForm
	held := s.feats()
	if form == nil || form.Title != "The feat you learn" || len(form.Fields[0].Options) != len(held) || slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return !f.Player }) {
		t.Fatalf("%+v, %+v", form, held)
	}
	s.mustRefuse(form, game.SceneAnswers{"old": {"level-4"}, "new": {"ability-score-improvement"}, "raise-ability-score-improvement": {"wisdom+2"}}, "Choose another feat than the one that goes.")
	s.mustRefuse(form, game.SceneAnswers{"old": {"versatile"}, "new": {"grappler"}}, "What Grappler raises: choose one.")
	before, slots := s.sheet(), s.slotsSpent(9)
	skills := held["versatile"].Proficiencies
	r := s.trip(wishFeat, 9, game.SceneAnswers{"old": {"versatile"}, "new": {"grappler"}, "raise-grappler": {"dexterity+1"}}, 1, 2, 50)
	sheet := s.sheet()
	if !srd521.HasFeat(sheet, "grappler") || sheet.Abilities["dexterity"].Score != before.Abilities["dexterity"].Score+1 || s.slotsSpent(9) != slots+1 || s.stress() == nil {
		t.Fatalf("%+v", r)
	}
	build := s.feats()["versatile"]
	if build.Feat != "grappler" || build.Wished != 20 || build.From != "Human Versatile Origin feat, replaced by a Wish" && build.From != "Human Versatile Origin feat" {
		t.Fatalf("%+v", build)
	}
	for _, skill := range skills {
		if sheet.Skills[skill].Value >= before.Skills[skill].Value && before.Skills[skill].Value > 0 {
			t.Errorf("still proficient in %s", skill)
		}
	}
	i := slices.IndexFunc(r.Results, func(r srd521.CohortResult) bool { return r.Target == "Sudden Learning" })
	has(t, r.Results[i].Outcome, "you lose Skilled: proficiency in ", " with all that it gave you, and have Grappler: Dexterity +1 instead.")
	// The next Wish asks again.
	s.refill()
	s.refused(castIntent(wishFeat, 9), "Say first which of your feats goes, and which one comes.")
}

// In a fight the lower Hit Point maximum reaches the character's own numbers there.
func TestIntegrationWishLearnsAFeatInAFight(t *testing.T) {
	s := newSceneTableOf(t, "human", "", "wizard", 6, true, map[string]int{"near": 30})
	s.hold(srd521.WishSpell)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,feats}',(SELECT jsonb_agg(CASE WHEN f->>'grant'='level-8' THEN '{"grant":"level-8","feat":"ability-score-improvement","increases":{"constitution":2}}'::jsonb ELSE f END) FROM jsonb_array_elements(stats->'srd521'->'features'->'feats') f)) WHERE id=$1`, s.actor)
	s.fight(s.names["near"])
	most := s.maxHP()
	form := s.shown(castIntent(wishFeat, 9)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"old": {"level-8"}, "new": {"savage-attacker"}}))
	p := s.previewIntent(castIntent(wishFeat, 9))
	has(t, strings.Join(p.Options, " "), "You lose Ability Score Improvement: Constitution +2 with all that it gave you, and have Savage Attacker instead.", "Hit Point maximum ")
	request := s.request(p, p.Targets[0].ID)
	s.rollsBack(request, []int{1, 2, 50}, actionStages...)
	s.replays(request, s.roll(request, 1, 2, 50))
	actor := s.encounter().Actors[slices.IndexFunc(s.encounter().Actors, func(a combat.EncounterActor) bool { return a.ID == s.actor })]
	if s.maxHP() != most-20 || actor.MaxHP != most-20 || actor.HP != s.myHP() || actor.HP > most-20 {
		t.Fatalf("%d of %d, and %+v in the fight; had %d", s.myHP(), s.maxHP(), actor, most)
	}
	s.sheet()
}

// A Fighter learns to cast with the ring, and a character without feats can't use it.
func TestIntegrationFighterLearnsWithTheRing(t *testing.T) {
	s := sceneTable{ruledTable: ruledTable{featureTable: newResourceTable(t, "fighter", 5, 10)}}
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, s.actor)
	ring := s.item("Ring of Three Wishes", `{"srd521_id":"ring-of-three-wishes","srd521_charges":3}`, true)
	s.refused(scrollIntent(wishFeat, ring), "You have no feat that a Wish can replace.")
	s.spend(map[string]any{"feats": []srd521.SelectedFeat{{Grant: "level-4", Feat: "savage-attacker"}}})
	form := s.shown(scrollIntent(wishFeat, ring)).SceneForm
	learn := func(values game.SceneAnswers, faces ...int) {
		t.Helper()
		s.must(s.answer(form, values))
		p := s.previewIntent(scrollIntent(wishFeat, ring))
		if !p.Available {
			t.Fatal(p.Reason)
		}
		s.roll(s.request(p, p.Targets[0].ID), faces...)
	}
	learn(game.SceneAnswers{"old": {"level-4"}, "new": {"magic-initiate"}, "list": {"wizard"}, "ability": {"intelligence"},
		"cantrip-1-wizard": {"fire-bolt"}, "cantrip-2-wizard": {"light"}, "spell-wizard": {"detect-magic"}}, 1, 2, 50)
	knows := func(spell string) bool {
		casting := s.sheet().Spellcasting
		return casting != nil && slices.ContainsFunc(casting.Spells, func(c srd521.Spell) bool { return c.ID == spell })
	}
	if !knows("fire-bolt") || !knows("detect-magic") {
		t.Fatalf("%+v", s.sheet().Spellcasting)
	}
	// What the character cast with the old feat goes on, and can still be ended.
	p := s.previewIntent(castIntent("detect-magic:initiate-wizard", 1))
	s.roll(s.request(p, p.Targets[0].ID), 1, 20)
	form = s.shown(scrollIntent(wishFeat, ring)).SceneForm
	learn(game.SceneAnswers{"old": {"level-4"}, "new": {"alert"}}, 1, 1, 50, 1, 1, 1, 1, 1, 1, 1, 1, 1, 20)
	if knows("fire-bolt") || !srd521.HasFeat(s.sheet(), "alert") {
		t.Fatalf("%+v", s.sheet().FeatGrants)
	}
	if held := s.concentrationOf(); held == nil || held.Spell != "detect-magic" {
		t.Fatalf("%+v", held)
	}
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if held := s.concentrationOf(); held != nil {
		t.Fatalf("%+v", held)
	}
}
