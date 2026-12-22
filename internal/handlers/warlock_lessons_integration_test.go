//go:build integration

package handlers_test

import (
	"slices"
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
