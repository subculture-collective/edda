package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// #647: the storyteller rules on each magic item that the Druid wears. A form wears the
// ones that fit, with their effects, and the rest merges.
func TestWildShapeWearsWhatFits(t *testing.T) {
	f := druidBuild(t, 5, "wolf", "cat")
	ring, cloak := magicRecord(t, RingOfProtectionID, "standard", "", true), magicRecord(t, CloakOfProtectionID, "standard", "", true)
	boots, belt := magicRecord(t, WingedBootsID, "standard", "", true), magicRecord(t, MagicWeaponFamily, "plus-1", "quarterstaff", false)
	shield := magicRecord(t, magicShieldFamily, "plus-1", "shield", false)
	items := [][]byte{ring, cloak, boots, belt, shield}
	stats := f.wearingStats(items...)
	names := func(things []WornThing) (out []string) {
		for _, thing := range things {
			out = append(out, thing.Name)
		}
		return out
	}
	// A weapon in hand and a Shield aren't asked about.
	if got := names(FormWearables(stats)); !slices.Equal(got, []string{"Ring of Protection", "Cloak of Protection", "Winged Boots"}) {
		t.Fatalf("wearables: %v", got)
	}
	if _, ruled := ReadFormWear(stats, "wolf"); ruled {
		t.Fatal("ruled before anyone said so")
	}
	ruling := RuleFormWear(stats, "wolf", []string{"item-0", "item-2", "item-9"})
	ruledStats := func(items ...[]byte) []byte {
		return f.statsWith(map[string]any{FormWearKey: ruling}, items...)
	}
	fits, ruled := ReadFormWear(ruledStats(items...), "wolf")
	if !ruled || !slices.Equal(names(fits), []string{"Ring of Protection", "Winged Boots"}) {
		t.Fatalf("%t %+v", ruled, fits)
	}
	if _, ruled := ReadFormWear(ruledStats(items...), "cat"); ruled {
		t.Fatal("the ruling on a wolf covers a cat")
	}
	if _, ruled := ReadFormWear(ruledStats(append(items, magicRecord(t, PeriaptOfHealthID, "standard", "", true))...), "wolf"); ruled {
		t.Fatal("the ruling covers an item put on since")
	}

	if _, _, _, err := AssumeWildShape(&f.build, f.sheet(), nil, "wolf:wear", 100); err == nil {
		t.Fatal("took a form that wears nothing")
	}
	if _, _, _, err := AssumeWildShape(&f.build, f.sheet(), nil, "wolf", 100, fits...); err == nil {
		t.Fatal("merged equipment stayed on")
	}
	_, _, r, err := AssumeWildShape(&f.build, f.sheet(), nil, "wolf:wear", 100, fits...)
	if err != nil || r.Equipment != EquipmentWear || !slices.Equal(r.Worn, []string{"Ring of Protection", "Winged Boots"}) || !slices.Equal(f.build.Features.WildShape.Worn, []string{"item-0", "item-2"}) {
		t.Fatalf("%+v %v", r, err)
	}
	stats = f.wearingStats(items...)
	project := func() *CharacterSheet {
		t.Helper()
		sheet, err := Project(stats, 5, 30, 38, 6500)
		if err != nil {
			t.Fatal(err)
		}
		return sheet
	}
	// The Wolf's Armor Class is 12, and the ring gives 1. The cloak and the Shield have merged.
	if ac := project().Defenses["armor-class"]; ac.Value != 13 || !strings.Contains(ac.Derivation[1].Label, "Ring of Protection") {
		t.Fatalf("Armor Class %+v", ac)
	}
	if got := WornByForm(stats); !slices.Equal(got, []string{"Ring of Protection", "Winged Boots"}) {
		t.Fatalf("the form wears %v", got)
	}
	for id, merged := range map[string]bool{"item-0": false, "item-1": true, "item-2": false, "item-3": true} {
		if itemMerged(&f.build, id, 200) != merged {
			t.Errorf("%s merged: %t", id, !merged)
		}
	}
	// What the boots do goes on in the form, and stops when they merge.
	power, _ := WornPowerOf(WingedBootsID)
	live := func() []byte {
		var all map[string]any
		_ = json.Unmarshal(f.wearingStats(items...), &all)
		all[PotionsKey] = []PotionEffect{power.Start("0b7c2f5e-7d6a-4a52-8a3d-5d3d0c2f9a11", ItemRecord{ItemFacts: ItemFacts{Instance: "item-2"}}, 90, false)}
		raw, _ := json.Marshal(all)
		return raw
	}
	if ended := EndedWornPowers(live(), 200, false); len(ended) != 0 {
		t.Fatalf("ended: %+v", ended)
	}
	f.build.Features.WildShape.Equipment, f.build.Features.WildShape.Worn = EquipmentMerge, nil
	stats = f.wearingStats(items...)
	if ac := project().Defenses["armor-class"].Value; ac != 12 || len(EndedWornPowers(live(), 200, false)) != 1 {
		t.Fatalf("merged: Armor Class %d", ac)
	}
	f.build.Features.WildShape.Worn = []string{"item-0"}
	if _, err := Project(f.wearingStats(items...), 5, 30, 38, 6500); err == nil {
		t.Fatal("merged equipment that is worn too was read")
	}
}
