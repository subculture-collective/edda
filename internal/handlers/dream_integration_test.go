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
)

// dreamTable is a level 20 Wizard whose acquaintance Bram is in another town.
func dreamTable(t *testing.T, spells ...string) sceneTable {
	t.Helper()
	s := travelTable(t, "wizard", append(spells, srd521.DreamSpell)...)
	s.exec(`UPDATE npcs SET location_id=$2 WHERE id=$1`, s.names["Bram"], s.place("Harrow Ford", ""))
	return s
}

func (s sceneTable) entranced(name string) bool {
	s.t.Helper()
	return s.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats#>'{srd521_conditions,instances}' @> '[{"condition":"incapacitated","source":"`+srd521.DreamSource+`"}]'`, s.names[name]) == 1
}

// A messenger waits in the trance until the creature sleeps, talks with it, and
// leaves whenever they like.
func TestIntegrationDreamVisitsASleeper(t *testing.T) {
	s := dreamTable(t, "detect-magic")
	visit := srd521.DreamSpell + ":" + srd521.DreamVisit
	enter, leave := srd521.DreamSpell+":"+srd521.StoryEnterDream, srd521.DreamSpell+":"+srd521.StoryEnd
	s.refused(castIntent(visit, 5), "Say whose dreams you enter")
	form := s.shown(castIntent(visit, 5)).SceneForm
	if form == nil || !slices.ContainsFunc(form.Fields[0].Options, func(o game.SceneOption) bool { return o.Label == "Bram" }) || len(form.Fields[1].Options) != 2 {
		t.Fatalf("form %+v", form)
	}
	ask := game.SceneAnswers{"who": {"Bram"}, "messenger": {"me"}, "what": {"Meet me at the old mill"}, "state": {"beyond"}, "why": {"Bram is an Elf who never sleeps"}}
	s.must(s.answer(form, ask))
	s.refused(castIntent(visit, 5), "can't reach Bram: Bram is an Elf who never sleeps.")
	delete(ask, "why")
	ask["state"], ask["hours"] = []string{"asleep"}, []string{"2"}
	s.must(s.answer(s.shown(castIntent(visit, 5)).SceneForm, ask))
	p := s.shown(castIntent(visit, 5))
	i := slices.IndexFunc(p.SceneForm.Fields, func(f game.SceneField) bool { return f.ID == "state" })
	if !p.Available || p.SceneForm.Needed || len(p.SceneForm.Fields[i].Value) != 0 || !strings.Contains(strings.Join(p.Options, " "), "goes to Bram. You said: “Meet me at the old mill”. You learn whether Bram sleeps when you cast it.") {
		t.Fatalf("preview %+v", p)
	}

	// The trance ends the caster's Concentration.
	s.confirm(s.request(s.previewIntent(castIntent("detect-magic", 1)), s.actor), 3)
	if s.concentrationOf() == nil {
		t.Fatal("no Concentration")
	}
	has(t, outcomes(s.trip(visit, 5, nil)), "Bram: sleeps for 1 hour 59 minutes more", "is in its dreams: “Meet me at the old mill”")
	if s.concentrationOf() != nil || !s.entranced("me") {
		t.Fatalf("in the trance: %+v", s.concentrationOf())
	}
	s.mustTell("The character lies in the trance now and is in the dreams of Bram, who sleeps for")
	s.refused(castIntent("detect-magic", 1), "You are in the trance of Dream.")
	s.refused(game.ActionIntent{Kind: srd521.LongRest}, "You are in the trance of Dream.")
	has(t, s.previewIntent(castIntent(leave, 0)).Targets[0].Label, "in the dreams of Bram")
	s.refused(castIntent(enter, 0), "No Dream of yours is there for that.")

	// Bram wakes, and falls asleep again.
	s.passes(2 * 3600)
	s.mustTell("Bram is awake as far as they know")
	s.refused(castIntent(enter, 0), "Ask the storyteller whether Bram sleeps now.")
	s.must(s.answer(s.shown(castIntent(enter, 0)).SceneForm, game.SceneAnswers{"state": {"awake"}}))
	s.refused(castIntent(enter, 0), "Bram is still awake.")
	s.must(s.answer(s.shown(castIntent(enter, 0)).SceneForm, game.SceneAnswers{"state": {"asleep"}, "hours": {"3"}}))
	has(t, s.follow(enter), "sleeps for 3 hours more")
	s.mustTell("is in the dreams of Bram")

	s.follow(leave)
	if s.entranced("me") || len(s.storyMagic()) != 0 {
		t.Fatalf("still in the trance: %+v", s.storyMagic())
	}

	// The storyteller can end it, and so does the time.
	s.refill()
	s.must(s.answer(s.shown(castIntent(visit, 5)).SceneForm, ask))
	s.trip(visit, 5, nil)
	if _, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Dream", Reason: "a hand shakes the messenger"}); err != nil || s.entranced("me") {
		t.Fatalf("shaken awake: %v", err)
	}
	s.refill()
	s.must(s.answer(s.shown(castIntent(visit, 5)).SceneForm, ask))
	s.trip(visit, 5, nil)
	s.passes(8*3600 + 60)
	if s.entranced("me") || len(s.storyMagic()) != 0 {
		t.Fatalf("after 8 hours: %+v", s.storyMagic())
	}
}

// A nightmare costs the sleeper its rest, and hurts it when it wakes: at its own
// time, or when a fight wakes it.
func TestIntegrationDreamGivesNightmares(t *testing.T) {
	s := dreamTable(t)
	fright := srd521.DreamSpell + ":" + srd521.DreamNightmare
	enter := srd521.DreamSpell + ":" + srd521.StoryEnterDream
	s.exec(`UPDATE npcs SET hp=NULL WHERE id=$1`, s.names["Bram"])
	ask := game.SceneAnswers{"who": {"Bram"}, "messenger": {"Ash"}, "what": {"I know what you buried under the mill and I am coming"}, "state": {"awake"}, s.block("Bram"): {"Wight"}}
	s.mustRefuse(s.shown(castIntent(fright, 5)).SceneForm, ask, "Say it in no more than 10 words.")
	ask["what"] = []string{"I know what you buried"}
	has(t, outcomes(s.trip(fright, 5, ask)), "Bram: is awake, and Ash knows it")
	if s.entranced("me") || !s.entranced("Ash") {
		t.Fatal("Ash is the messenger")
	}
	s.mustTell("Ash lies in the trance now. Bram is awake as far as they know")
	s.hold(srd521.DispelMagicLow)
	has(t, s.dispels(3, "Dream", 20), "Dream: ")
	if s.entranced("Ash") {
		t.Fatal("a dispelled Dream keeps Ash in the trance")
	}
	s.trip(fright, 5, ask)
	s.must(s.answer(s.shown(castIntent(enter, 0)).SceneForm, game.SceneAnswers{"state": {"asleep"}, "hours": {"6"}}))
	has(t, s.nightmare(enter, 0, 1), "hears “I know what you buried” in its dream and fails the Wisdom save", "18 psychic damage when it wakes in 6 hours")
	if s.entranced("Ash") || len(s.storyMagic()) != 0 {
		t.Fatalf("the spell goes on: %+v", s.storyMagic())
	}
	s.mustTell("gave Bram a nightmare with the message “I know what you buried”. Bram gains no benefit from this rest, sleeps for 6 hours more and takes 18 Psychic damage on waking")
	if got := s.hp(s.names["Bram"]); got != 82 {
		t.Fatalf("%d Hit Points before waking", got)
	}
	s.passes(6 * 3600)
	if got := s.hp(s.names["Bram"]); got != 64 {
		t.Fatalf("%d Hit Points after waking", got)
	}
	s.mustTell("woke with 18 Psychic damage, which Edda has dealt")
	s.passes(3600)
	if got := s.hp(s.names["Bram"]); got != 64 {
		t.Fatalf("%d Hit Points an hour later", got)
	}
	s.passes(24 * 3600)
	if strings.Contains(s.tells(), "nightmare") {
		t.Fatalf("a day later: %s", s.tells())
	}

	// A save, and a sleeper too weak to live through it.
	ask["state"], ask["hours"] = []string{"asleep"}, []string{"1"}
	s.must(s.answer(s.shown(castIntent(fright, 5)).SceneForm, ask))
	s.refill()
	has(t, s.nightmare(fright, 5, 20), "succeeds on the Wisdom save: the nightmare does nothing to it")
	s.exec(`UPDATE npcs SET hp=10 WHERE id=$1`, s.names["Bram"])
	s.must(s.answer(s.shown(castIntent(fright, 5)).SceneForm, ask))
	s.refill()
	s.nightmare(fright, 5, 1)
	s.passes(3600)
	if s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND hp=0 AND NOT alive AND properties#>>'{srd521_death,cause}'='damage'`, s.names["Bram"]) != 1 {
		t.Fatal("Bram lives")
	}
	s.mustTell("and died of the 18 Psychic damage")

	// A fight wakes a sleeper.
	s.meets("Bones")
	ask["who"], ask["hours"] = []string{"Bones"}, []string{"8"}
	delete(ask, s.block("Bram"))
	ask[s.block("Bones")] = []string{"Wight"}
	s.exec(`UPDATE npcs SET hp=82 WHERE id=$1`, s.names["Bones"])
	s.must(s.answer(s.shown(castIntent(fright, 5)).SceneForm, ask))
	s.refill()
	s.nightmare(fright, 5, 1)
	s.disclose("Bones")
	s.admit("wight", s.names["Bones"], 20, "none")
	s.fight(s.names["Bones"])
	enc := s.encounter()
	i := slices.IndexFunc(enc.Actors, func(a combat.EncounterActor) bool { return a.ID == s.names["Bones"] })
	if enc.Actors[i].HP != 64 || s.hp(s.names["Bones"]) != 64 {
		t.Fatalf("woken with %d and %d Hit Points", enc.Actors[i].HP, s.hp(s.names["Bones"]))
	}
}

// nightmare casts or uses Dream where the sleeper has to save.
func (s sceneTable) nightmare(entry string, slot, face int) string {
	s.t.Helper()
	p := s.previewIntent(castIntent(entry, slot))
	if !p.Available || len(p.Targets) == 0 {
		s.t.Fatalf("%s: %+v", entry, p)
	}
	return outcomes(receiptAs[srd521.CohortCastReceipt](s.t, s.confirm(s.request(p, p.Targets[0].ID), face)))
}

// Dream starts no fight, and reaches nobody on another plane.
func TestIntegrationDreamRefusals(t *testing.T) {
	s := dreamTable(t)
	visit := srd521.DreamSpell + ":" + srd521.DreamVisit
	s.trip(visit, 5, game.SceneAnswers{"who": {"Bram"}, "messenger": {"me"}, "what": {"Hello"}, "state": {"awake"}})
	s.meets("Bones")
	s.admit("skeleton", s.names["Bones"], 20, "none")
	p := s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	if p.Available || p.Reason != "You are in the trance of Dream. Dismiss the spell to leave it." {
		t.Fatalf("a fight in the trance: %+v", p)
	}
	s.exec(`UPDATE locations SET properties=jsonb_build_object('`+srd521.PlaneKey+`','Hades') WHERE id=(SELECT location_id FROM npcs WHERE id=$1)`, s.names["Bram"])
	s.follow(srd521.DreamSpell + ":" + srd521.StoryEnd)
	form := s.shown(castIntent(visit, 5)).SceneForm
	if form == nil || slices.ContainsFunc(form.Fields[0].Options, func(o game.SceneOption) bool { return o.ID == s.names["Bram"].String() }) {
		t.Fatalf("on another plane: %+v", form)
	}
}
