package srd521

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMagicGiftNamed(t *testing.T) {
	for name, want := range map[string]struct {
		item, rarity string
		level        int
		properties   string
	}{
		"+1 longsword":                  {"+1 Longsword", "uncommon", 1, `{"srd521_base":"srd-5.2.1:content/items/longsword/variant/standard","srd521_id":"longsword","srd521_item":"srd-5.2.1:content/items/weapon-1-2-or-3/variant/plus-1"}`},
		"Longsword, +2":                 {"+2 Longsword", "rare", 5, ""},
		"a +1 Shield":                   {"+1 Shield", "uncommon", 1, ""},
		"+1 Plate":                      {"+1 Plate Armor", "rare", 5, ""},
		"Greater Healing Potion":        {"Potion of Healing (greater)", "uncommon", 1, ""},
		"Potion of Supreme Healing":     {"Potion of Healing (supreme)", "very rare", 11, ""},
		"Ring of Fire Resistance":       {"Ring of Fire Resistance", "rare", 5, ""},
		"Chain Mail of Cold Resistance": {"Chain Mail of Cold Resistance", "rare", 5, `{"srd521_base":"srd-5.2.1:content/items/chain-mail/variant/standard","srd521_id":"chain-mail","srd521_item":"srd-5.2.1:content/items/armor-of-resistance/variant/standard","srd521_resistance":"cold"}`},
		"Belt of Stone Giant Strength":  {"Belt of Frost or Stone Giant Strength", "very rare", 11, ""},
		"Belt of Storm Giant Strength":  {"Belt of Storm Giant Strength", "legendary", 17, ""},
		"scroll of Fireball":            {"Spell Scroll of Fireball", "uncommon", 1, `{"srd521_id":"spell-scroll","srd521_item":"srd-5.2.1:content/items/spell-scroll/variant/level-3","srd521_scroll":{"level":3,"spell":"fireball"}}`},
		"Spell Scroll of Sacred Flame":  {"Spell Scroll of Sacred Flame", "common", 1, ""},
		"Scroll of True Strike":         {"Spell Scroll of True Strike", "common", 1, ""},
		"Scroll of Counterspell":        {"Spell Scroll of Counterspell", "uncommon", 1, ""},
		"Finger of Death Spell Scroll":  {"Spell Scroll of Finger of Death", "very rare", 11, ""},
		"Spell Scroll of Wish":          {"Spell Scroll of Wish", "legendary", 17, ""},
		"the Cloak of Protection":       {"Cloak of Protection", "uncommon", 1, ""},
		"Wand of Magic Missiles":        {"Wand of Magic Missiles", "uncommon", 1, ""},
	} {
		gift, found, err := MagicGiftNamed(name)
		if err != nil || !found || gift.Item.Name != want.item || gift.Rarity() != want.rarity || gift.FromLevel() != want.level || gift.Item.Gives() == "" {
			t.Errorf("%s: %+v %v %v", name, gift, found, err)
		}
		if got, _ := json.Marshal(gift.Properties); want.properties != "" && string(got) != want.properties {
			t.Errorf("%s: %s", name, got)
		}
		if gift.Permanent() == (strings.Contains(name, "ealing") || strings.Contains(strings.ToLower(name), "scroll")) {
			t.Errorf("%s: permanent %v", name, gift.Permanent())
		}
	}
	for name, want := range map[string]string{
		"Flame Tongue":                "Flame Tongue Longsword",
		"Sun Blade":                   "Edda doesn't play the Sun Blade yet",
		"Ring of Resistance":          "damage type",
		"Belt of Giant Strength":      "name the giant",
		"Weapon, +1":                  "made from",
		"Spell Scroll":                "name the scroll's spell",
		"Amulet of the Planes":        "doesn't play",
		"+1 Arrows":                   "",
		"Longsword":                   "",
		"Potion of Healing":           "",
		"Ring of Slashing Resistance": "",
	} {
		_, found, err := MagicGiftNamed(name)
		if want == "" {
			if found || err != nil {
				t.Errorf("%s: %v %v", name, found, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The tool's text names only what can be given.
	for name := range strings.SplitSeq(PlayedMagicItems(), "; ") {
		if strings.Contains(name, ",") || strings.Contains(name, "(") {
			continue
		}
		if _, found, err := MagicGiftNamed(name); !found || err != nil {
			t.Errorf("the tool names %q: %v %v", name, found, err)
		}
	}
}
