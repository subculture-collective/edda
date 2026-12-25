package srd521

import (
	"slices"
	"strings"
	"testing"
)

// Clone needs a diamond, which is consumed, and a vessel for the clone (SRD 5.2.1 PDF
// p. 115).
func TestCloneContract(t *testing.T) {
	spell, ok := StorySpellByID(CloneSpell)
	if !ok || spell.Level != 8 || spell.Casting != CastingHour || spell.RangeFeet != 5 || !spell.Somatic || !spell.Costly || !spell.Stays || !spell.Lasts() || spell.Concentration != 0 || spell.Seconds != 0 {
		t.Fatalf("contract %+v", spell)
	}
	if CloneGrows != 120*24*60*60 {
		t.Errorf("a clone grows for %d seconds", CloneGrows)
	}
	needs := map[string]int{}
	for _, n := range spellComponentNeeds[CloneSpell] {
		needs[n.id] = n.gp * n.count
	}
	if len(needs) != 2 || needs[RevivifyDiamondID] != 1000 || needs[SealableVesselID] != 2000 {
		t.Errorf("components %+v", needs)
	}
	if ContingencyHolds(CloneSpell) {
		t.Error("Contingency holds Clone")
	}
}

// The caster chooses the age, and the later uses have texts of their own.
func TestCloneTexts(t *testing.T) {
	spell, _ := StorySpellByID(CloneSpell)
	for choice, want := range map[string][3]string{
		CloneSameAge: {"Where the vessel stands", "alive", "It has the creature's age."},
		CloneYounger: {"how old a younger clone is", "Can the vessel hold it", "It is younger than the creature."},
		StoryWake:    {"How the creature died", "free and willing", "has none of its equipment"},
		StoryGather:  {"How you reach the old body", "Are its belongings still there", "is with it again"},
	} {
		if asks := spell.AsksFor(choice); !strings.Contains(asks, want[0]) {
			t.Errorf("%s asks %q", choice, asks)
		}
		if check := spell.CheckFor(choice, 8); !strings.Contains(check, want[1]) {
			t.Errorf("%s: check %q", choice, check)
		}
		if effect := spell.EffectFor(choice, 8); !strings.Contains(effect, want[2]) {
			t.Errorf("%s: effect %q", choice, effect)
		}
		if StoryUse(choice) != (choice == StoryWake || choice == StoryGather) {
			t.Errorf("%s: later use %v", choice, StoryUse(choice))
		}
	}
	uses := []string{}
	for _, c := range spell.Uses(false) {
		uses = append(uses, c.ID)
		if !c.Slotless {
			t.Errorf("%s takes a slot", c.ID)
		}
	}
	if !slices.Contains(uses, StoryWake) || !slices.Contains(uses, StoryGather) || slices.Contains(uses, StoryEnd) {
		t.Errorf("uses %q", uses)
	}
}
