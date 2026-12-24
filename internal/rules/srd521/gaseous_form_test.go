package srd521

import (
	"slices"
	"strings"
	"testing"
)

// #2151 #1340: what the mist gives its target, and nothing it doesn't.
func TestGaseousFormWards(t *testing.T) {
	mist := Wards{Mist: "cast"}
	for _, ability := range abilityNames {
		labels, sources := mist.Advantage(SavingThrow, ability)
		want := ability == "strength" || ability == "dexterity" || ability == "constitution"
		if (len(labels) == 1 && labels[0] == GaseousFormAdvantage && sources[0] == SourceID(GaseousFormSpell)) != want {
			t.Errorf("a %s save: %v %v", ability, labels, sources)
		}
		if labels, _ := mist.Advantage(AbilityCheck, ability); len(labels) != 0 {
			t.Errorf("a %s check: %v", ability, labels)
		}
	}
	if labels, _ := mist.Advantage(DeathSavingThrow, ""); len(labels) != 0 {
		t.Errorf("a Death Saving Throw: %v", labels)
	}
	if WardSource(GaseousFormAdvantage) != SourceID(GaseousFormSpell) {
		t.Error("the Advantage has no source")
	}
	if mist.Immune(ConditionProne) != GaseousFormSpell || mist.Immune(ConditionCharmed) != "" || (Wards{}).Immune(ConditionProne) != "" {
		t.Error("only the mist is Immune to Prone, and only to that")
	}
	var types []string
	for _, r := range (Wards{Mist: "cast", Feast: "feast"}).Resistances() {
		types = append(types, r.DamageType)
	}
	if !slices.Equal(types, []string{"poison", "bludgeoning", "piercing", "slashing"}) || len((Wards{}).Resistances()) != 0 {
		t.Errorf("Resistances %v", types)
	}
	if c := mist.Capabilities(); len(c) != 1 || c[0].ID != GaseousFormSpell || !strings.Contains(c[0].Label, "cloud of mist") {
		t.Errorf("on the sheet: %+v", c)
	}
}

// #2357 I16: an attuned Belt of Dwarvenkind rolls d100 once at each dawn, and a
// beard grows on 50 or less.
func TestGrowBeard(t *testing.T) {
	dawns := func(ids ...string) (events []WandRechargeEvent) {
		for _, id := range ids {
			events = append(events, WandRechargeEvent{ID: id, Kind: RechargeDawn, Authoritative: true, PlaneHasDawn: true})
		}
		return events
	}
	belt := ItemFacts{Instance: "belt", ID: BeltOfDwarvenkindID, Owned: true, Attuned: true}
	got, err := GrowBeard(&belt, dawns("dawn:2", "dawn:3"), &zeroFaces{51, 50})
	if err != nil || len(got) != 2 || got[0].Grown || got[0].Roll != 51 || !got[1].Grown || got[1].Roll != 50 || got[1].ItemID != "belt" || got[1].EventID != "dawn:3" {
		t.Fatalf("two dawns: %+v %v", got, err)
	}
	if note := BeardNote("Bram", got); !strings.Contains(note, "grown Bram a full beard") {
		t.Errorf("note %q", note)
	}
	if note := BeardNote("Bram", got[:1]); note != "" {
		t.Errorf("no beard: %q", note)
	}
	if again, err := GrowBeard(&belt, dawns("dawn:3"), &zeroFaces{1}); err != nil || len(again) != 0 {
		t.Errorf("the same dawn again: %+v %v", again, err)
	}
	loose, cloak := ItemFacts{ID: BeltOfDwarvenkindID}, ItemFacts{ID: CloakOfElvenkindID, Attuned: true}
	for _, item := range []*ItemFacts{&loose, &cloak} {
		if got, err := GrowBeard(item, dawns("dawn:4"), &zeroFaces{1}); err != nil || got != nil {
			t.Errorf("%s, attuned %v: %+v %v", item.ID, item.Attuned, got, err)
		}
	}
	if !slices.Contains(ClockItems(), BeltOfDwarvenkindID) {
		t.Error("a dawn doesn't reach the belt")
	}
}
