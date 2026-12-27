package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #1515: both menus offer Skilled's outline until a lesson gives Skilled.
func TestSkilledLessonIsOffered(t *testing.T) {
	offered := func(level int, invocations ...string) (open, step bool) {
		b := warlockCaster(resourceBuild(t, "warlock", level, 16), invocations, "eldritch-blast").build
		open = slices.ContainsFunc(warlockOpenChoices(&b, level), func(c CreationChoice) bool { return c.EntryID == "invocation/"+skilledLesson })
		return open, slices.Contains(warlockStepInvocations(&b, level+1), skilledLesson)
	}
	if open, step := offered(2); !open || !step {
		t.Fatalf("level 2: menu %t, level gain %t", open, step)
	}
	if open, step := offered(1); open || !step {
		t.Fatalf("level 1: menu %t, level gain %t", open, step)
	}
	if open, step := offered(2, skilledLesson+":insight,stealth,perception"); open || step {
		t.Fatalf("held: menu %t, level gain %t", open, step)
	}
}

// #1515: Alert then Skilled, each once, with their sheet effects; every other
// lesson is refused.
func TestLessonsOfTheFirstOnes(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 2, 16), []string{"armor-of-shadows"}, "eldritch-blast")
	before := g.sheet()
	pb := before.Proficiency.Value
	b := g.build
	for _, entry := range []string{"invocation/lessons-of-the-first-ones:alert", "invocation/lessons-of-the-first-ones:skilled:insight,stealth,perception"} {
		next, choice, err := ApplyWarlockChoice(&b, 2, entry)
		if err != nil {
			t.Fatal(entry, err)
		}
		if len(choice.Added) == 0 || len(choice.Removed) != 0 {
			t.Fatalf("%s: %+v", entry, choice)
		}
		b = *next
	}
	g.build = b
	sheet := g.sheet()
	if got := sheet.Defenses["initiative"].Value; got != before.Defenses["initiative"].Value+pb {
		t.Fatalf("initiative %d", got)
	}
	for _, skill := range []string{"insight", "stealth", "perception"} {
		if sheet.Skills[skill].Value != before.Skills[skill].Value+pb {
			t.Fatalf("%s %d", skill, sheet.Skills[skill].Value)
		}
	}
	if sheet.PassivePerception.Value.Value != before.PassivePerception.Value.Value+pb || !HasFeat(sheet, FeatAlert) || HasFeat(sheet, FeatSavageAttacker) {
		t.Fatalf("passive %d, feats", sheet.PassivePerception.Value.Value)
	}

	one := warlockCaster(resourceBuild(t, "warlock", 2, 16), []string{"lessons-of-the-first-ones:alert"}, "eldritch-blast").build
	for entry, want := range map[string]string{
		"invocation/lessons-of-the-first-ones:alert":                               "already have",
		"invocation/lessons-of-the-first-ones:grappler":                            "Origin feat",
		"invocation/lessons-of-the-first-ones:ability-score-improvement":           "Origin feat",
		"invocation/lessons-of-the-first-ones":                                     "Origin feat",
		"invocation/lessons-of-the-first-ones:magic-initiate:cleric":               "Take the lesson first",
		"invocation/lessons-of-the-first-ones:savage-attacker:history":             "no further choice",
		"invocation/lessons-of-the-first-ones:skilled":                             "exactly 3",
		"invocation/lessons-of-the-first-ones:skilled:insight,stealth":             "exactly 3",
		"invocation/lessons-of-the-first-ones:skilled:insight,stealth,arcana":      "already proficient",
		"invocation/lessons-of-the-first-ones:skilled:insight,stealth,basket-lore": "not a skill or tool",
	} {
		if _, _, err := ApplyWarlockChoice(&one, 2, entry); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", entry, err)
		}
	}
	savage := warlockCaster(resourceBuild(t, "warlock", 2, 16), []string{"lessons-of-the-first-ones:savage-attacker"}, "eldritch-blast")
	if !HasFeat(savage.sheet(), FeatSavageAttacker) {
		t.Fatal("no Savage Attacker")
	}
	// A second Skilled gives the same feat again, even with other skills.
	skilled := warlockCaster(resourceBuild(t, "warlock", 2, 16), []string{"lessons-of-the-first-ones:skilled:insight,stealth,perception"}, "eldritch-blast").build
	if _, _, err := ApplyWarlockChoice(&skilled, 2, "invocation/lessons-of-the-first-ones:skilled:deception,medicine,nature"); err == nil || !strings.Contains(err.Error(), "different Origin feat") {
		t.Fatal("Skilled twice:", err)
	}
	// Without Pact Magic nothing would cast Magic Initiate's spells.
	mundane := resourceBuild(t, "warlock", 2, 16).build
	if _, _, err := ApplyWarlockChoice(&mundane, 2, "invocation/"+initiateLesson); err == nil || !strings.Contains(err.Error(), "Pact Magic") {
		t.Fatal("no Pact Magic:", err)
	}
	early := warlockCaster(resourceBuild(t, "warlock", 1, 16), nil, "eldritch-blast").build
	if _, _, err := ApplyWarlockChoice(&early, 1, "invocation/lessons-of-the-first-ones:alert"); err == nil || !strings.Contains(err.Error(), "level 2") {
		t.Fatal("level 1:", err)
	}
}

// #1515: the lesson opens a Magic Initiate choice beside the background's.
// Another list is needed for it, and both end with the invocation.
func TestMagicInitiateLesson(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"armor-of-shadows"}, "eldritch-blast", "chill-touch")
	saves := func(entry string) {
		t.Helper()
		_, chosen, err := ResolveFeatSelection(&g.build, g.sheet(), 5, entry)
		if err != nil {
			t.Fatal(entry, err)
		}
		if err := SaveClassFeat(&g.build, *chosen); err != nil {
			t.Fatal(entry, err)
		}
	}
	refuses := func(entry, want string) {
		t.Helper()
		if _, _, err := ResolveFeatSelection(&g.build, g.sheet(), 5, entry); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s: %v, want %q", entry, err, want)
		}
	}
	const cleric = "lessons/magic-initiate/list=cleric+ability=charisma+cantrips=sacred-flame,guidance+spell=cure-wounds"
	refuses(cleric, "")
	next, _, err := ApplyWarlockChoice(&g.build, 5, "invocation/"+initiateLesson)
	if err != nil {
		t.Fatal(err)
	}
	g.build = *next
	open := g.sheet()
	i := slices.IndexFunc(open.FeatGrants, func(f FeatGrantStatus) bool { return f.Grant == lessonsGrant })
	if i < 0 || open.FeatGrants[i].Feat != "" || len(open.FeatGrants[i].InitiateSpells) != 3 || !slices.ContainsFunc(open.CreationChoices, func(c CreationChoice) bool { return c.EntryID == "lessons/magic-initiate" }) {
		t.Fatalf("open grant: %+v, %+v", open.FeatGrants, open.CreationChoices)
	}
	if _, _, err := ApplyWarlockChoice(&g.build, 5, "invocation/"+initiateLesson); err == nil || !strings.Contains(err.Error(), "already have") {
		t.Fatal("twice:", err)
	}
	refuses("lessons/alert", "")
	saves(cleric)
	sheet := g.sheet()
	freeCast := func(r Resource) bool { return r.ID == "magic-initiate-cleric" }
	if !slices.ContainsFunc(sheet.Resources, freeCast) {
		t.Fatalf("no free cast: %+v", sheet.Resources)
	}
	for _, id := range []string{"sacred-flame", "guidance", "cure-wounds"} {
		if !slices.ContainsFunc(sheet.Spellcasting.Spells, func(s Spell) bool { return s.ID == id }) {
			t.Errorf("%s is missing", id)
		}
	}
	if reason := initiateReplaceReason(savedFeats(&g.build)[0], 5); reason == "" {
		t.Error("a spell of the feat was replaceable without a new level")
	}

	next, choice, err := ApplyWarlockChoice(&g.build, 5, "replace-invocation/"+initiateLesson+"/devils-sight")
	if err != nil || len(choice.Removed) == 0 {
		t.Fatal(choice, err)
	}
	if len(savedFeats(next)) != 0 || len(savedFeats(&g.build)) != 1 {
		t.Fatalf("feats %+v, before %+v", savedFeats(next), savedFeats(&g.build))
	}
	g.build = *next
	if after := g.sheet(); slices.ContainsFunc(after.FeatGrants, func(f FeatGrantStatus) bool { return f.Grant == lessonsGrant }) || slices.ContainsFunc(after.Resources, freeCast) {
		t.Fatalf("after: %+v", after.FeatGrants)
	}
}
