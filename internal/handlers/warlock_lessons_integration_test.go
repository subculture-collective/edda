//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #1515: the menu offers Lessons of the First Ones (Alert), and the typed
// Skilled lesson follows it, each saved once with its effect.
func TestIntegrationWarlockLessonsOfTheFirstOnes(t *testing.T) {
	f := newWarlockTable(t, 2, map[string]any{"invocations": []string{"armor-of-shadows"}}, "eldritch-blast", "chill-touch", "bane", "charm-person", "comprehend-languages")
	choose := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ChooseWarlock, EntryID: entry}
	}
	before := f.sheet()
	alert := "invocation/lessons-of-the-first-ones:alert"
	if !slices.ContainsFunc(before.CreationChoices, func(c srd521.CreationChoice) bool { return c.EntryID == alert }) {
		t.Fatalf("not offered: %+v", before.CreationChoices)
	}
	f.refused(choose("invocation/lessons-of-the-first-ones:grappler"), "Origin feat")
	snapshot := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(choose(alert))
	if !p.Available || campaignSnapshot(t, f.campaign) != snapshot {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	f.replays(request, result)
	f.refused(choose(alert), "already have")

	skilled := "invocation/lessons-of-the-first-ones:skilled:deception,stealth,nature"
	p = f.previewIntent(choose(skilled))
	if !p.Available {
		t.Fatalf("preview: %+v", p)
	}
	request = f.request(p, uuid.Nil)
	request, result = f.races(request)
	f.replays(request, result)

	sheet := f.sheet()
	pb := sheet.Proficiency.Value
	if sheet.Defenses["initiative"].Value != before.Defenses["initiative"].Value+pb || sheet.Skills["stealth"].Value != before.Skills["stealth"].Value+pb {
		t.Fatalf("effects: %+v %+v", sheet.Defenses["initiative"], sheet.Skills["stealth"])
	}
	want := []string{"armor-of-shadows", "lessons-of-the-first-ones:alert", "lessons-of-the-first-ones:skilled:deception,stealth,nature"}
	if got := f.savedBuild().Features.Invocations; !slices.Equal(got, want) {
		t.Fatalf("saved: %v", got)
	}
}

// #1515: a Sage Warlock takes Magic Initiate again as a lesson at level 2, casts
// with it, and loses it with the invocation at level 3.
func TestIntegrationWarlockLessonMagicInitiate(t *testing.T) {
	e := createdPlayer(t, "warlock", "sage", "a")
	foe := e.creature("Ogre", 100, 30, "none")
	e.confirm(e.request(e.chooseFeat("background/magic-initiate/list=wizard+ability=charisma+cantrips=fire-bolt,ray-of-frost+spell=magic-missile")))
	lesson := "lessons-of-the-first-ones:magic-initiate"
	// step gains a level with the first offered spells and the given picks.
	step := func(level int, picks ...string) {
		t.Helper()
		e.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, e.mira, classLevelXP[level])
		parts := []string{"fixed"}
		for _, g := range e.sheetOf(e.mira).LevelChoices() {
			if len(g.Replace) > 0 {
				continue
			}
			mine := slices.DeleteFunc(slices.Clone(picks), func(p string) bool { return !strings.HasPrefix(p, g.Verb+"/") })
			for _, id := range g.Options {
				entry := g.Verb + "/" + id
				if len(mine) < g.Count && !strings.HasPrefix(id, "lessons-") && !slices.Contains(mine, entry) {
					mine = append(mine, entry)
				}
			}
			if g.Verb == "subclass" {
				mine = []string{"subclass/" + g.Options[0]}
			}
			parts = append(parts, mine...)
		}
		for _, p := range picks {
			if strings.HasPrefix(p, "replace-") {
				parts = append(parts, p)
			}
		}
		intent := game.ActionIntent{ActorID: e.mira, Kind: srd521.AdvanceLevel, EntryID: strings.Join(parts, "+")}
		p := e.prepare(intent)
		if !p.Available {
			t.Fatalf("level %d %s: %s", level, intent.EntryID, p.Reason)
		}
		e.confirm(e.request(intent))
	}
	step(2, "invocation/"+lesson)
	sheet := e.sheetOf(e.mira)
	if len(sheet.CreationChoices) != 1 || sheet.CreationChoices[0].EntryID != "lessons/magic-initiate" {
		t.Fatalf("choices %+v", sheet.CreationChoices)
	}
	playerText(t, sheet.CreationChoices[0].Label)
	const cleric = "lessons/magic-initiate/list=cleric+ability=charisma+cantrips=sacred-flame,guidance+spell=cure-wounds"
	for entry, want := range map[string]string{
		"lessons/magic-initiate/list=wizard+ability=charisma+cantrips=light,mending+spell=shield": "different spell list",
		"lessons/magic-initiate/list=cleric+ability=charisma+cantrips=sacred-flame+spell=bless":   "two different cantrips",
		"lessons/alert": "",
	} {
		if p := e.prepare(e.chooseFeat(entry)); p.Available || !strings.Contains(p.Reason, want) {
			t.Errorf("%s: %+v", entry, p)
		}
	}
	chosen := e.confirm(e.request(e.chooseFeat(cleric)))
	playerText(t, chosen.Narrative)
	if !strings.Contains(chosen.Narrative, "for as long as you have the invocation") || !strings.Contains(e.feats(), `"grant": "lessons"`) || e.resource("magic-initiate-cleric") != "1/1" || e.resource("magic-initiate-wizard") != "1/1" {
		t.Fatalf("%s: %s", chosen.Narrative, e.feats())
	}
	if p := e.prepare(e.chooseFeat("replace/magic-initiate/list=cleric+drop=guidance+add=light")); p.Available || !strings.Contains(p.Reason, "gain a new level") {
		t.Fatalf("replaced at the same level: %+v", p)
	}

	e.cast("sacred-flame", 0, foe)
	e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.mira)
	free := e.spell("cure-wounds:initiate-cleric", 1)
	pact := e.resource("pact-slot")
	e.confirm(e.request(free, e.mira))
	if e.resource("magic-initiate-cleric") != "0/1" || e.resource("magic-initiate-wizard") != "1/1" || e.resource("pact-slot") != pact {
		t.Fatalf("after the free cast: %+v", e.sheetOf(e.mira).Resources)
	}
	e.unavailable("cure-wounds:initiate-cleric", 1, "since your last Long Rest")
	e.setClock(24 * 3600)
	e.rest("")
	if e.resource("magic-initiate-cleric") != "1/1" {
		t.Fatalf("after a Long Rest: %+v", e.sheetOf(e.mira).Resources)
	}

	step(3, "replace-invocation/"+lesson+"/devils-sight")
	if feats := e.feats(); strings.Contains(feats, "lessons") || !strings.Contains(feats, `"grant": "background"`) {
		t.Fatalf("saved %s", feats)
	}
	e.unavailable("cure-wounds:initiate-cleric", 1, "")
	if p := e.prepare(e.spell("magic-missile:initiate-wizard", 1)); !p.Available {
		t.Fatalf("the background's feat: %s", p.Reason)
	}
}
