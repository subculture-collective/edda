package srd521

import (
	"slices"
	"testing"
)

func TestLocateCreatureContractAndChoices(t *testing.T) {
	spell, ok := CohortSpellByID(LocateCreatureSpell)
	if !ok || spell.Level != 4 || spell.Casting != CastingAction || spell.ConcentrationFor(4) != 3600 || spell.RangeFeet != 1000 || !spell.Somatic || spell.MaterialText != "fur from a bloodhound" || !spell.ChoiceRequired() {
		t.Fatalf("contract: %+v", spell)
	}
	var ids []string
	for _, c := range spell.Choices() {
		ids = append(ids, c.ID)
	}
	for _, want := range []string{"specific", "nearest-humanoid", "nearest-dragon", CohortSense} {
		if !slices.Contains(ids, want) {
			t.Errorf("no choice %q in %v", want, ids)
		}
	}
	if _, choice, ok := ParseCohortEntry(LocateCreatureSpell + ":nearest-dragon"); !ok || choice != "nearest-dragon" {
		t.Error("a listed kind did not parse")
	}
	for _, bad := range []string{LocateCreatureSpell + ":nearest-wizard", LocateCreatureSpell + ":nearest-", LocateCreatureSpell + ":any"} {
		if _, _, ok := ParseCohortEntry(bad); ok {
			t.Errorf("%q parsed", bad)
		}
	}
	if !LocateCreatureKind("fiend") || LocateCreatureKind("wizard") || LocateCreatureKind("") {
		t.Error("kinds")
	}
	// The Paladin list names it at level 4.
	if listed, ok := PaladinListSpell(LocateCreatureSpell); !ok || listed.Level != 4 {
		t.Errorf("Paladin list: %+v %v", listed, ok)
	}
}

// #943: Break Enchantment ends only the Charmed and Frightened instances a
// creature of a listed type made.
func TestDispelBreakInstancesFollowTheCreatorsType(t *testing.T) {
	types := map[string]string{"fiend": "fiend", "undead": "undead", "human": "humanoid", "unknown": "", "aberration": "aberration"}
	typeOf := func(creator string) string { return types[creator] }
	c := Conditions{Instances: []ConditionInstance{
		{ID: "a", Condition: ConditionCharmed, Source: prefix + "spells/charm-person", Creator: "fiend"},
		{ID: "b", Condition: ConditionFrightened, Source: prefix + "spells/fear", Creator: "undead"},
		{ID: "c", Condition: ConditionCharmed, Source: prefix + "spells/charm-person", Creator: "human"},
		{ID: "d", Condition: ConditionCharmed, Source: prefix + "spells/charm-person", Creator: "unknown"},
		{ID: "e", Condition: ConditionCharmed, Source: prefix + "spells/charm-person", Creator: "aberration"},
		{ID: "f", Condition: ConditionPoisoned, Source: prefix + "spells/ray-of-sickness"},
		{ID: "g", Condition: ConditionCharmed, Source: prefix + "spells/charm-person", Creator: "gone"},
	}}
	var got []string
	for _, i := range DispelBreakInstances(c, typeOf) {
		got = append(got, i.ID)
	}
	// Dispel Evil and Good names no Aberration; a Poisoned condition is not its.
	if !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("instances: %v", got)
	}
	// The ending adapter ends exactly the one named instance, and only for
	// Charmed or Frightened.
	r, err := ResolveConditionEnd(c, ConditionEndEvent{Source: DispelBreakSource, Conditions: []string{ConditionCharmed}, InstanceID: "a"})
	if err != nil || len(r.Ended) != 1 || len(r.After.Instances) != len(c.Instances)-1 {
		t.Fatalf("end: %+v %v", r, err)
	}
	if _, err := ResolveConditionEnd(c, ConditionEndEvent{Source: DispelBreakSource, Conditions: []string{ConditionPoisoned}, InstanceID: "f"}); err == nil {
		t.Error("Break Enchantment ended Poisoned")
	}
	if _, err := ResolveConditionEnd(c, ConditionEndEvent{Source: DispelBreakSource, Conditions: []string{ConditionCharmed}}); err == nil {
		t.Error("Break Enchantment ended every instance at once")
	}
}

func TestDispelEvilAndGoodOffersBreakEnchantmentAsAFollowUp(t *testing.T) {
	spell, _ := CohortSpellByID(DispelEvilAndGoodSpell)
	i := slices.IndexFunc(spell.Choices(), func(c SpellChoice) bool { return c.ID == CohortBreak })
	if i < 0 || !spell.Choices()[i].Slotless || !FollowUp(CohortBreak) {
		t.Fatalf("choices: %+v", spell.Choices())
	}
	if spell.ChoiceRequired() {
		t.Error("the plain cast needs no choice")
	}
}
