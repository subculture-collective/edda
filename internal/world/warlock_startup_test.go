package world

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestNativeWarlockStartupChoices(t *testing.T) {
	profile := &CharacterProfile{Name: "Test Warlock", Concept: "Human Warlock", Background: "Soldier", RulesChoices: &RulesChoices{Origin: "Human", Class: "Warlock", Background: "Soldier", Warlock: &srd521.WarlockStartingChoices{
		Alignment: "Lawful Good", ClassSkills: []string{"arcana", "deception"}, Invocation: "armor-of-shadows",
		Cantrips: []string{"eldritch-blast", "mage-hand"}, Prepared: []string{"charm-person", "hellish-rebuke"},
	}}}
	build, err := ValidateRulesCharacter(profile)
	if err != nil {
		t.Fatal(err)
	}
	stats, err := build.Stats()
	if err != nil {
		t.Fatal(err)
	}
	hp := build.WarlockStartingHP()
	sheet, err := srd521.Project(stats, 1, hp, hp, 0)
	if err != nil {
		t.Fatal(err)
	}
	if hp != 10 || len(sheet.CreationChoices) != 2 {
		t.Fatalf("pending Warlock HP %d, choices %+v", hp, sheet.CreationChoices)
	}
	for name, bad := range map[string]srd521.WarlockStartingChoices{
		"duplicate skill":       {ClassSkills: []string{"arcana", "arcana"}},
		"third skill":           {ClassSkills: []string{"arcana", "deception", "religion"}},
		"ineligible invocation": {Alignment: "Lawful Good", ClassSkills: []string{"arcana", "deception"}, Invocation: "misty-visions", Cantrips: []string{"eldritch-blast", "mage-hand"}, Prepared: []string{"charm-person", "hellish-rebuke"}},
	} {
		t.Run(name, func(t *testing.T) {
			copyProfile := *profile
			choices := *profile.RulesChoices
			choices.Warlock = &bad
			copyProfile.RulesChoices = &choices
			if _, err := ValidateRulesCharacter(&copyProfile); err == nil {
				t.Fatal("accepted invalid Warlock choices")
			}
		})
	}
	for _, control := range []struct{ concept, background, class string }{{"Human Fighter", "Soldier", "Fighter"}, {"Human Cleric", "Acolyte", "Cleric"}} {
		got, err := ValidateRulesCharacter(&CharacterProfile{Name: "Baseline", Concept: control.concept, Background: control.background})
		if err != nil || got.Class != control.class {
			t.Fatalf("control %s: %v, %v", control.class, got, err)
		}
		if _, err := got.Stats(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestNativeWarlockOfferedSpellAndInvocationChoices(t *testing.T) {
	for _, id := range []string{"eldritch-blast", "mage-hand", "minor-illusion", "poison-spray", "prestidigitation", "true-strike", "charm-person", "expeditious-retreat", "hellish-rebuke", "hex", "protection-from-evil-and-good"} {
		if _, ok := srd521.WarlockListSpell(id); !ok {
			t.Errorf("offered choice %s is not a Warlock spell", id)
		}
		if _, ok := srd521.CohortSpellByID(id); !ok {
			t.Errorf("offered choice %s has no qualified cast", id)
		}
	}
}
