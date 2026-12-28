package srd521

import (
	"encoding/json"
	"strings"
	"testing"
)

// #2357 I33: a Potion of Poison passes for a Potion of Healing until somebody knows better.
func TestPotionOfPoison(t *testing.T) {
	known := potionRecord(t, PotionOfPoisonID, "standard", nil)
	p, ok := ReadHealingPotion(known)
	if !ok || !p.Known() || p.Count != 4 || p.Sides != 6 || FalsePotion(known) || !strings.Contains(p.Effect(), "DC 13 Constitution") {
		t.Fatalf("known: %+v %v %s", p, ok, p.Effect())
	}
	name, properties := FalseHealing()
	raw, err := json.Marshal(properties)
	if err != nil {
		t.Fatal(err)
	}
	hidden, ok := ReadHealingPotion(raw)
	healing, _ := HealingPotionFor(HealingPotionIdentity)
	if !ok || hidden.Known() || !hidden.Poison || !FalsePotion(raw) || hidden.Name != healing.Name || hidden.Effect() != healing.Effect() || name != healing.Name {
		t.Fatalf("disguised: %+v %q", hidden, hidden.Effect())
	}
	item, ok := ReadMagicItem(raw)
	if !ok || item.Family != healingPotionSlug || !item.Playable() || strings.Contains(item.Gives(), "oison") {
		t.Fatalf("the record gives it away: %+v %s", item, item.Gives())
	}
	found, ok := IdentifyMagicItem(raw)
	if !ok || found.Name != "Potion of Poison" || !strings.Contains(found.Learned(), "4d6 Poison damage") {
		t.Fatalf("identified: %+v", found)
	}
	revealed, err := json.Marshal(KnownPoison())
	if err != nil {
		t.Fatal(err)
	}
	if p, ok := ReadHealingPotion(revealed); !ok || !p.Known() {
		t.Fatalf("revealed: %+v %v", p, ok)
	}
	gift, ok, err := MagicGiftNamed("Potion of Poison")
	if err != nil || !ok || gift.Permanent() || !strings.Contains(gift.Item.Gives(), "4d6 Poison damage") {
		t.Fatalf("gift: %+v %v %v", gift, ok, err)
	}
	r, err := ResolvePoisonPotion(p, 30, &attackDice{values: []int{0, 1, 2, 3}})
	if err != nil || r.Poison.Damage != 10 || r.HPAfter != 30 {
		t.Fatalf("damage: %+v %v", r, err)
	}
}

// Each Potion of Longevity after the first is 10 percent likelier to age its drinker.
func TestPotionOfLongevity(t *testing.T) {
	var body Longevity
	for i, tc := range []struct {
		faces []int
		years int
		text  string
	}{
		{[]int{2}, -9, "grows 9 years younger, though"},
		{[]int{10, 0}, -16, "grows 7 years younger (11 on 1d100 against a 10 percent"},
		{[]int{19, 5}, -4, "ages by 12 years (20 on 1d100 against a 20 percent"},
	} {
		var text string
		var err error
		body, text, err = body.Drink(&attackDice{values: tc.faces})
		if err != nil || body.Years != tc.years || body.Drunk != i+1 || !strings.HasPrefix(text, tc.text) {
			t.Fatalf("potion %d: %+v %q %v", i+1, body, text, err)
		}
	}
	raw, err := json.Marshal(map[string]any{LongevityKey: body})
	if err != nil {
		t.Fatal(err)
	}
	if got := ReadLongevity(raw); got != body || got.Text() != "the body is 4 years younger than its age, though never younger than 13" {
		t.Fatalf("read %+v: %s", got, got.Text())
	}
}
