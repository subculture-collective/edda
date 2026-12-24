//go:build integration

package handlers_test

import (
	"maps"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// heldTable is a level 20 caster who has met creatures of one stat block, 20
// feet away.
func heldTable(t *testing.T, class, block string, spells, names []string) sceneTable {
	t.Helper()
	s := newSceneTable(t, class, map[string]int{"wizard": 4}[class]+8*b2i(class != "wizard"), false, nil)
	s.meets(names...)
	for _, id := range spells {
		s.hold(id)
	}
	here := game.SceneAnswers{"here": names, "distance_feet": {"20"}}
	for _, name := range names {
		here[s.block(name)] = []string{block}
	}
	s.must(s.answer(s.form(companySubject), here))
	return s
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// joins has a creature the caster met take part in the next fight.
func (s sceneTable) joins(name, slug string) {
	s.t.Helper()
	s.disclose(name)
	s.admit(slug, s.names[name], 20, "none")
}

// tells is what the storyteller reads about the character's magic.
func (s sceneTable) tells() string {
	s.t.Helper()
	lines, err := game.SceneEffects(s.t.Context(), testPool, s.campaign, s.actor, s.clock())
	s.must(err)
	return strings.Join(lines, "\n")
}

func (s sceneTable) mustTell(want string) {
	s.t.Helper()
	if got := s.tells(); !strings.Contains(got, want) {
		s.t.Fatalf("the storyteller reads %q, want %q", got, want)
	}
}

// holding names whom the caster's spells hold.
func (s sceneTable) holding() string {
	s.t.Helper()
	out := []string{}
	for _, m := range s.storyMagic() {
		for _, one := range m.Held {
			out = append(out, m.Spell+" "+one.Name)
		}
	}
	return strings.Join(out, ", ")
}

// asked answers what a cast asks about, casts it on these creatures and returns
// the results.
func (s sceneTable) asked(entry string, slot int, values game.SceneAnswers, face int, names ...string) string {
	s.t.Helper()
	cast := castIntent(entry, slot)
	form := s.shown(cast).SceneForm
	if form == nil {
		s.t.Fatalf("%s asks nothing: %+v", entry, s.shown(cast))
	}
	s.must(s.answer(form, values))
	return s.held(entry, slot, face, names...)
}

func (s sceneTable) held(entry string, slot, face int, names ...string) string {
	s.t.Helper()
	p := s.previewIntent(castIntent(entry, slot))
	if !p.Available {
		s.t.Fatalf("%s: %+v", entry, p)
	}
	request := s.request(p, s.names[names[0]])
	if p.MaxTargets > 1 {
		request.TargetID = uuid.Nil
		for _, name := range names {
			request.TargetIDs = append(request.TargetIDs, s.names[name])
		}
	}
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(request, face)))
}

func has(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Fatalf("%q, want %q", got, want)
		}
	}
}

func (s sceneTable) does(kind string) string {
	s.t.Helper()
	return s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: kind}), uuid.Nil), 2).Narrative
}

// A charm works between fights, goes into the next one with the creature, comes
// back out of it, and ends when the caster hurts the creature, who then knows.
func TestIntegrationCharmsLastBetweenFights(t *testing.T) {
	s := heldTable(t, "wizard", "Wight", []string{srd521.CharmMonsterSpell, srd521.MagicMissileSpell}, []string{"Bones", "Rattle"})
	s.emptyHands()
	has(t, s.held(srd521.CharmMonsterSpell, 5, 1, "Bones", "Rattle"), "Bones: fails", "Charmed by you")
	if got := s.holding(); got != "charm-monster Bones, charm-monster Rattle" {
		t.Fatalf("holding %q", got)
	}
	s.mustTell("Charm Monster")
	if got := s.tells(); !strings.Contains(got, "Bones and Rattle") || strings.Contains(got, "once charmed") {
		t.Fatalf("while the charm lasts: %s", got)
	}

	// Both are in the fight, and neither fights the caster.
	for _, name := range []string{"Bones", "Rattle"} {
		s.joins(name, "wight")
	}
	s.fight(s.names["Bones"])
	enc := s.encounter()
	charmed := 0
	for _, a := range enc.Afflictions {
		if a.Spell == srd521.CharmMonsterSpell && a.CasterID == s.actor && a.EndsRound > enc.Round+500 {
			charmed++
		}
	}
	inside := len(enc.Actors) - 1
	if charmed != inside || inside == 0 || !enc.AtPeace() {
		t.Fatalf("in the fight: %+v", enc.Afflictions)
	}
	if n := len(s.storyMagic()); (n > 0) != (inside < 2) {
		t.Fatalf("still held outside: %q", s.holding())
	}
	has(t, s.does(combat.EncounterStandDown), "Nobody left standing fights you. The fight is over.")
	if s.encounter().Status != "completed" {
		t.Fatalf("the fight goes on: %+v", s.encounter())
	}
	for _, name := range []string{"Bones", "Rattle"} {
		if !strings.Contains(s.holding(), name) {
			t.Fatalf("the charm didn't outlast the fight: %q %s %s", s.holding(), s.word(`SELECT COALESCE(stats->>'srd521_story_magic','none') FROM player_characters WHERE id=$1`, s.actor), s.word(`SELECT properties::text FROM npcs WHERE id=$1`, s.names[name]))
		}
	}

	// A fight ends what the owner said about the company.
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bones", "Rattle"}, "distance_feet": {"20"}, s.block("Bones"): {"Wight"}, s.block("Rattle"): {"Wight"}}))
	p := s.previewIntent(castIntent(srd521.MagicMissileSpell, 1))
	request := s.request(p, uuid.Nil)
	for range 3 {
		request.TargetIDs = append(request.TargetIDs, s.names["Bones"])
	}
	has(t, s.confirm(request, 10).Narrative, "Bones took damage: Charm Monster ends on it.")
	if got := s.holding(); got != "charm-monster Rattle" {
		t.Fatalf("holding %q", got)
	}
	s.mustTell("once charmed Bones with Charm Monster. Bones knows it")
	// The other one learns of it when the hour is over.
	s.passes(3700)
	s.mustTell("once charmed Rattle with Charm Monster")
	if got := s.holding(); got != "" {
		t.Fatalf("holding %q", got)
	}
}

// The storyteller judges a suggestion in the player's own words, and can end it
// when the creature has done what it asks.
func TestIntegrationSuggestionInYourOwnWords(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.SuggestionSpell, srd521.MassSuggestionSpell}, []string{"Bram", "Tam"})
	words := srd521.SuggestionSpell + ":" + srd521.SuggestWords
	s.refused(castIntent(srd521.SuggestionSpell+":"+srd521.SuggestLeave, 2), "That suggestion is for a fight.")
	s.refused(castIntent(words, 2), "Say what you suggest and to whom")
	fetch := game.SceneAnswers{"who": {"Bram"}, "what": {"Fetch the key to the vault and give it to me"}, "possible": {"yes"}, "does": {"goes"}}
	with := func(field string, values ...string) game.SceneAnswers {
		out := maps.Clone(fetch)
		out[field] = values
		return out
	}
	form := s.shown(castIntent(words, 2)).SceneForm
	s.mustRefuse(form, with("what", strings.Repeat("word ", 26)), "no more than 25 words")
	no := with("possible", "no")
	no["why"] = []string{"Bram is deaf"}
	delete(no, "does")
	s.must(s.answer(form, no))
	s.refused(castIntent(words, 2), "The storyteller says that can't be done: Bram is deaf.")

	has(t, s.asked(words, 2, fetch, 1, "Bram"), "Bram: fails")
	if s.concentrationOf() == nil || s.holding() != "suggestion Bram" {
		t.Fatalf("holding %q while concentrating on %+v", s.holding(), s.concentrationOf())
	}
	s.mustTell("“Fetch the key to the vault and give it to me”")
	story := game.NewStoryService(testPool)
	if _, err := story.EndMagic(s.t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Suggestion", Reason: "Bram brought the key"}); err != nil {
		t.Fatal(err)
	}
	if s.concentrationOf() != nil || s.holding() != "" {
		t.Fatalf("after its end: %q, %+v", s.holding(), s.concentrationOf())
	}

	// A success leaves nothing to concentrate on.
	s.refill()
	has(t, s.asked(words, 2, fetch, 20, "Bram"), "succeeds")
	if s.concentrationOf() != nil || s.holding() != "" {
		t.Fatalf("after a success: %q, %+v", s.holding(), s.concentrationOf())
	}

	// Mass Suggestion holds several, and one of them can be done before the rest.
	many := with("who", "Bram", "Tam")
	has(t, s.asked(srd521.MassSuggestionSpell+":"+srd521.SuggestWords, 6, many, 1, "Bram", "Tam"), "Bram: fails", "Tam: fails")
	if _, err := story.EndMagic(s.t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Mass Suggestion", Which: "Tam", Reason: "Tam is back"}); err != nil {
		t.Fatal(err)
	}
	if s.holding() != "mass-suggestion Bram" || s.concentrationOf() != nil {
		t.Fatalf("holding %q", s.holding())
	}

	// In a fight Bram does what the storyteller said, and still does after it.
	s.joins("Bram", "bandit")
	s.fight(s.names["Bram"])
	if enc := s.encounter(); len(enc.Afflictions) != 1 || enc.Afflictions[0].Order != srd521.SuggestLeave || enc.Afflictions[0].What != fetch["what"][0] {
		t.Fatalf("in the fight: %+v", enc.Afflictions)
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterStandDown, EntryID: "now"}, "Choose a supported encounter action.")
	s.does(combat.EncounterStandDown)
	if got := s.storyMagic(); s.holding() != "mass-suggestion Bram" || got[0].What != fetch["what"][0] || got[0].Order != srd521.SuggestLeave {
		t.Fatalf("after the fight: %+v", got)
	}
}

// Dominate Monster outside a fight: damage makes the creature save again.
func TestIntegrationDominationOutsideAFight(t *testing.T) {
	s := heldTable(t, "wizard", "Wight", []string{srd521.DominateMonsterSpell, srd521.MagicMissileSpell}, []string{"Bones"})
	s.emptyHands()
	has(t, s.held(srd521.DominateMonsterSpell, 8, 1, "Bones"), "Bones: fails")
	if c := s.concentrationOf(); c == nil || c.Spell != srd521.DominateMonsterSpell || s.holding() != "dominate-monster Bones" {
		t.Fatalf("holding %q, %+v", s.holding(), c)
	}
	missiles := func(face int) string {
		t.Helper()
		s.refill()
		s.exec(`UPDATE npcs SET hp=82 WHERE id=$1`, s.names["Bones"])
		p := s.previewIntent(castIntent(srd521.MagicMissileSpell, 1))
		request := s.request(p, uuid.Nil)
		for range 3 {
			request.TargetIDs = append(request.TargetIDs, s.names["Bones"])
		}
		return s.confirm(request, face).Narrative
	}
	has(t, missiles(1), "Bones fails the repeated Wisdom save: Dominate Monster holds.")
	if s.holding() != "dominate-monster Bones" {
		t.Fatalf("holding %q", s.holding())
	}
	has(t, missiles(20), "Bones succeeds on the repeated Wisdom save: Dominate Monster ends on it.")
	if s.holding() != "" || s.concentrationOf() != nil {
		t.Fatalf("holding %q, %+v", s.holding(), s.concentrationOf())
	}
}

// memories are what spells made a creature remember.
func (s sceneTable) memories(name string) string {
	s.t.Helper()
	return s.word(`SELECT COALESCE(properties->>'srd521_memory','') FROM npcs WHERE id=$1`, s.names[name])
}

// Modify Memory outside a fight takes hold at once, and Remove Curse or Greater
// Restoration undoes it.
func TestIntegrationModifyMemory(t *testing.T) {
	s := heldTable(t, "bard", "Commoner", []string{srd521.ModifyMemorySpell, srd521.GreaterRestoration}, []string{"Bram"})
	s.component(srd521.RestorationDustID, 100)
	erase := srd521.ModifyMemorySpell + ":" + srd521.MemoryErase
	s.refused(castIntent(erase, 5), "Say whose memory you modify and how")
	form := s.shown(castIntent(erase, 5)).SceneForm
	has(t, form.Help, "within the last 24 hours")
	has(t, s.shown(castIntent(erase, 7)).SceneForm.Help, "within the last 30 days")
	has(t, s.asked(erase, 5, game.SceneAnswers{"who": {"Bram"}, "what": {"The strangers who asked about the vault"}, "possible": {"yes"}}, 1, "Bram"), "Bram: fails", "no longer remembers this: “The strangers who asked about the vault”")
	if s.concentrationOf() != nil || s.holding() != "" {
		t.Fatalf("after the casting: %q, %+v", s.holding(), s.concentrationOf())
	}
	s.mustTell("has modified a memory of Bram, who no longer remembers this: “The strangers who asked about the vault”")
	if body := s.characterBody(); strings.Contains(body, "srd521_held_ruling") || strings.Contains(body, "srd521_story_magic") {
		t.Fatal("the character shows the storyteller's records")
	}

	// It stays when the character casts it on another memory, and both are undone.
	s.refill()
	create := srd521.ModifyMemorySpell + ":" + srd521.MemoryCreate
	has(t, s.asked(create, 5, game.SceneAnswers{"who": {"Bram"}, "what": {"A drinking contest with the captain"}, "possible": {"yes"}}, 1, "Bram"), "which never happened")
	s.mustTell("A drinking contest")
	s.mustTell("asked about the vault")
	s.refill()
	restore := s.previewIntent(castIntent(srd521.GreaterRestoration+":"+srd521.GreaterRestorationMemory, 5))
	if len(restore.Targets) != 0 {
		t.Fatalf("20 feet is out of reach: %+v", restore.Targets)
	}
	form = s.form(companySubject)
	s.must(s.answer(form, game.SceneAnswers{"here": {"Bram"}, "touch": {"Bram"}, "distance_feet": {"20"}, s.block("Bram"): {"Commoner"}}))
	has(t, s.held(srd521.GreaterRestoration+":"+srd521.GreaterRestorationMemory, 5, 1, "Bram"), "Bram: remembers what truly happened")
	if got := s.memories("Bram"); got != "" || strings.Contains(s.tells(), "memory") {
		t.Fatalf("restored: %q %s", got, s.tells())
	}
}

func TestIntegrationRemoveCurseRestoresAMemory(t *testing.T) {
	s := heldTable(t, "wizard", "Commoner", []string{srd521.RemoveCurseSpell}, []string{"Bram"})
	s.emptyHands()
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bram"}, "touch": {"Bram"}, "distance_feet": {"20"}, s.block("Bram"): {"Commoner"}}))
	s.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_memory}',$2::jsonb) WHERE id=$1`, s.names["Bram"], `[{"cast_id":"`+uuid.NewString()+`","caster_id":"`+uuid.NewString()+`","choice":"erase-memory","what":"The fire","at":1}]`)
	has(t, s.held(srd521.RemoveCurseSpell, 3, 1, "Bram"), "Bram: remembers what truly happened")
	if got := s.memories("Bram"); got != "" {
		t.Fatalf("restored: %q", got)
	}
}

// In a fight the caster needs a minute of concentration to describe the memory,
// and damage to the creature ends it with nothing changed.
func TestIntegrationModifyMemoryInAFight(t *testing.T) {
	s := heldTable(t, "bard", "Wight", []string{srd521.ModifyMemorySpell, srd521.ViciousMockerySpell}, []string{"Bram"})
	erase := srd521.ModifyMemorySpell + ":" + srd521.MemoryErase
	cast := func() {
		t.Helper()
		s.refill()
		has(t, s.asked(erase, 5, game.SceneAnswers{"who": {"Bram"}, "what": {"The ambush"}, "possible": {"yes"}}, 1, "Bram"), "Bram: fails")
		foe := s.encounter().FocusFoe()
		if !foe.Has(srd521.ConditionCharmed) || !foe.Has(srd521.ConditionIncapacitated) || s.concentrationOf() == nil || s.holding() != "modify-memory Bram" {
			t.Fatalf("%+v, holding %q", foe.Instances, s.holding())
		}
	}
	s.joins("Bram", "wight")
	s.fight(s.names["Bram"])
	cast()
	s.does(combat.EncounterEndTurn)
	narrative := s.at(srd521.ViciousMockerySpell, 0, "Bram", 1)
	has(t, narrative, "Modify Memory ends on Bram, and nothing it remembers has changed.")
	if s.memories("Bram") != "" || s.concentrationOf() != nil || s.holding() != "" || s.encounter().FocusFoe().Has(srd521.ConditionIncapacitated) {
		t.Fatalf("after the damage: %q %+v", s.memories("Bram"), s.encounter().FocusFoe().Instances)
	}

	s.does(combat.EncounterEndTurn)
	cast()
	s.does(combat.EncounterEndTurn)
	has(t, s.does(srd521.EndConcentration), "The memory takes hold: Bram no longer remembers this: “The ambush”.")
	has(t, s.memories("Bram"), "The ambush")
	if s.holding() != "" || s.concentrationOf() != nil {
		t.Fatalf("holding %q", s.holding())
	}
}
