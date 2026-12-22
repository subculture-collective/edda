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
		"invocation/lessons-of-the-first-ones:magic-initiate":                      "not played",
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
	early := warlockCaster(resourceBuild(t, "warlock", 1, 16), nil, "eldritch-blast").build
	if _, _, err := ApplyWarlockChoice(&early, 1, "invocation/lessons-of-the-first-ones:alert"); err == nil || !strings.Contains(err.Error(), "level 2") {
		t.Fatal("level 1:", err)
	}
}
