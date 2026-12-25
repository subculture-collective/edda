package srd521

import (
	"slices"
	"strings"
	"testing"
)

func TestHeldSpells(t *testing.T) {
	for _, id := range []string{CharmPersonSpell, CharmMonsterSpell, DominateBeastSpell, DominatePersonSpell, DominateMonsterSpell, SuggestionSpell, MassSuggestionSpell, ModifyMemorySpell, HoldPersonSpell, HoldMonsterSpell, SleepSpell, BlindnessDeafnessSpell, PowerWordStunSpell, IrresistibleDanceSpell} {
		s, ok := LastingSpellByID(id)
		if !IsHeldSpell(id) || !ok || s.Label == "" {
			t.Errorf("%s: %+v", id, s)
		}
	}
	for _, id := range []string{FleshToStoneSpell, UnseenServantSpell, ""} {
		if IsHeldSpell(id) {
			t.Errorf("%q holds a creature", id)
		}
	}
	memory, ok := CohortSpellByID(ModifyMemorySpell)
	if !ok || memory.Level != 5 || memory.Concentration != 60 || memory.RangeFeet != 30 || !memory.ChoiceRequired() {
		t.Fatalf("Modify Memory: %+v", memory)
	}
	choices := []string{}
	for _, c := range memory.Choices() {
		choices = append(choices, c.ID)
		if c.ID != StoryEnd && !HeldAsks(ModifyMemorySpell, c.ID) {
			t.Errorf("%s asks nothing", c.ID)
		}
	}
	for _, id := range []string{MemoryErase, MemoryRecall, MemoryChange, MemoryCreate} {
		if !slices.Contains(choices, id) {
			t.Errorf("no %s among %v", id, choices)
		}
	}
	if HeldAsks(ModifyMemorySpell, "") || HeldAsks(SuggestionSpell, SuggestLeave) || !HeldAsks(MassSuggestionSpell, SuggestWords) {
		t.Error("the wrong castings ask the storyteller")
	}
}

// The spells whose creatures save again on each of their turns.
func TestTurnHolds(t *testing.T) {
	for _, c := range []struct {
		spell, choice, condition, ability, effect string
		seconds                                   int
		concentration, humanoid, wakes            bool
	}{
		{HoldPersonSpell, "", ConditionParalyzed, "wisdom", "Paralyzed", 60, true, true, false},
		{HoldMonsterSpell, "", ConditionParalyzed, "wisdom", "Paralyzed", 60, true, false, false},
		{SleepSpell, "", ConditionIncapacitated, "wisdom", "asleep", 60, true, false, true},
		{BlindnessDeafnessSpell, ConditionBlinded, ConditionBlinded, "constitution", "Blinded", 60, false, false, false},
		{BlindnessDeafnessSpell, ConditionDeafened, ConditionDeafened, "constitution", "Deafened", 60, false, false, false},
		{PowerWordStunSpell, "", ConditionStunned, "constitution", "Stunned", 0, false, false, false},
		{IrresistibleDanceSpell, "", ConditionCharmed, "wisdom", "dances", 60, true, false, false},
	} {
		a, ok := AfflictionByID(c.spell)
		if !ok || !a.Repeat || a.Ability != c.ability || a.Seconds != c.seconds || a.Concentration != c.concentration || a.Humanoid != c.humanoid || a.DamageEnds != c.wakes || a.Source != SourceID(c.spell) {
			t.Errorf("%s: %+v", c.spell, a)
		}
		if i, ok := AfflictionInstance(c.spell, c.choice, "cast", "caster"); !ok || i.Condition != c.condition || i.Source != a.Source || (i.Creator != "") != (c.condition == ConditionCharmed) {
			t.Errorf("%s: %+v", c.spell, i)
		}
		s, _ := HeldSpellByID(c.spell)
		effect := s.Effect
		if c.choice != "" {
			effect = senseEffect(c.choice)
		}
		if !strings.Contains(effect, c.effect) {
			t.Errorf("%s: %s", c.spell, effect)
		}
	}
	if stun, _ := HeldSpellByID(PowerWordStunSpell); stun.Seconds != StunSpan {
		t.Errorf("Power Word Stun lasts %d seconds", stun.Seconds)
	}
}

func TestRepeatedSaves(t *testing.T) {
	for _, c := range []struct {
		faces      []int
		rounds, at int
		save       AreaSave
	}{
		{[]int{10}, 10, 6, AreaSave{DC: 12, Modifier: 2}},
		{[]int{1, 9, 20}, 10, 18, AreaSave{DC: 12, Modifier: 2}},
		{[]int{1, 2, 3}, 3, 0, AreaSave{DC: 12, Modifier: 2}},
		{nil, 0, 0, AreaSave{DC: 12, Modifier: 2}},
		// A Heightened Spell rolls each of them twice.
		{[]int{20, 1, 15, 16}, 10, 12, AreaSave{DC: 12, Modifier: 2, Disadvantage: true}},
	} {
		dice := &faceDice{faces: c.faces}
		if got, err := RepeatedSaves(c.save, c.rounds, dice); err != nil || got != c.at || len(dice.faces) != 0 {
			t.Errorf("%+v: free after %d seconds, %d dice left (%v)", c, got, len(dice.faces), err)
		}
	}
}

func TestSuggestionAndMemory(t *testing.T) {
	for words, valid := range map[string]bool{"": false, "  ": false, "Go home": true, strings.TrimSpace(strings.Repeat("go ", 25)): true, strings.Repeat("go ", 26): false} {
		if SuggestionValid(words) != valid {
			t.Errorf("%q: valid %t", words, !valid)
		}
	}
	for slot, span := range map[int]string{5: "24 hours", 6: "7 days", 7: "30 days", 8: "365 days", 9: "any time"} {
		if got := MemorySpan(slot); !strings.Contains(got, span) {
			t.Errorf("slot %d: %s", slot, got)
		}
	}
	memories := AlteredMemories([]byte(`{"srd521_memory":[{"cast_id":"a","choice":"erase-memory","what":"The fire","at":1},{"what":""}]}`))
	if len(memories) != 1 || memories[0].Line() != "no longer remembers this: “The fire”" {
		t.Fatalf("memories: %+v", memories)
	}
	if got := AlteredMemories([]byte(`{`)); got != nil {
		t.Fatalf("broken properties: %+v", got)
	}
	aware := []byte(`{"srd521_charm_aware":{"cast_id":"a","caster_id":"b","spell":"charm-person","from":100}}`)
	if _, ok := DecodeCharmAwareness(aware, 99); ok {
		t.Error("it knows while the charm lasts")
	}
	if got, ok := DecodeCharmAwareness(aware, 100); !ok || got.CasterID != "b" {
		t.Errorf("after the charm: %+v", got)
	}
}

func TestImprisonment(t *testing.T) {
	spell, ok := CohortSpellByID(ImprisonmentSpell)
	if !ok || !IsHeldSpell(ImprisonmentSpell) || spell.Level != 9 || spell.RangeFeet != 30 || spell.Concentration != 0 || spell.Casting != CastingMinute || !spell.Costly || !spell.ChoiceRequired() {
		t.Fatalf("Imprisonment: %+v", spell)
	}
	if held, _ := HeldSpellByID(ImprisonmentSpell); !held.Dispelled {
		t.Error("it should last until dispelled")
	}
	hides := map[string]bool{PrisonBurial: true, PrisonDemiplane: true, PrisonGem: true, PrisonChains: false, PrisonSlumber: false}
	if len(spell.Choices()) != len(hides) {
		t.Errorf("prisons: %+v", spell.Choices())
	}
	for _, c := range spell.Choices() {
		if want, known := hides[c.ID]; !known || PrisonHides(c.ID) != want || !HeldAsks(ImprisonmentSpell, c.ID) {
			t.Errorf("prison %+v", c)
		}
	}
	if HeldAsks(ImprisonmentSpell, "") || PrisonHides("") {
		t.Error("no prison was chosen")
	}
	for prison, want := range map[string]string{PrisonChains: "Restrained", PrisonSlumber: "Unconscious", PrisonBurial: "", PrisonGem: ""} {
		if got := AfflictionCondition(ImprisonmentSpell, prison); !strings.EqualFold(got, want) {
			t.Errorf("%s: %q", prison, got)
		}
	}
	immune := []byte(`{"srd521_imprisonment_immune":100}`)
	if PrisonImmune(immune, 90) != 10 || PrisonImmune(immune, 100) != 0 || PrisonImmune(nil, 0) != 0 {
		t.Error("the immunity after a successful save is wrong")
	}
	for id, want := range map[string]bool{LocateCreatureSpell: true, ScryingSpell: true, HuntersMarkSpell: false} {
		if PerceivesCreature(id) != want {
			t.Errorf("%s: %t", id, !want)
		}
	}
}
