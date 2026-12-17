package srd521

import (
	"slices"
	"testing"
)

func TestParseItemEntry(t *testing.T) {
	for entry, want := range map[string]struct {
		item string
		fast bool
		ok   bool
	}{
		"abc":            {"abc", false, true},
		"abc:fast-hands": {"abc", true, true},
		"abc:other":      {"", false, false},
		"":               {"", false, false},
		":fast-hands":    {"", false, false},
	} {
		item, fast, ok := ParseItemEntry(entry)
		if item != want.item || fast != want.fast || ok != want.ok {
			t.Errorf("%q: %q %v %v", entry, item, fast, ok)
		}
	}
}

// A wand saved before item actions has its full charges; saved charges,
// attunement and the recharge history are read back.
func TestDecodeItemRecord(t *testing.T) {
	r, ok := DecodeItemRecord("w", []byte(`{"srd521_id":"wand-of-magic-detection"}`), true, true)
	if !ok || r.Charges == nil || *r.Charges != WandMaxCharges || !r.Held || r.Attuned {
		t.Fatalf("legacy wand: %+v", r)
	}
	r, ok = DecodeItemRecord("w", []byte(`{"srd521_id":"wand-of-magic-detection","srd521_charges":0,"srd521_recharged":["dawn:2"]}`), true, false)
	if !ok || *r.Charges != 0 || r.Held || !slices.Equal(r.Recharged, []string{"dawn:2"}) {
		t.Fatalf("saved wand: %+v", r)
	}
	r, ok = DecodeItemRecord("c", []byte(`{"srd521_id":"cloak-of-protection","srd521_attuned":true,"srd521_cursed":true}`), true, true)
	if !ok || !r.Attuned || !r.Cursed || r.Charges != nil || UnattuneReason(r) == "" {
		t.Fatalf("cursed cloak: %+v", r)
	}
	r.Cursed = false
	if UnattuneReason(r) != "" {
		t.Fatal("an attuned cloak can be ended by a Short Rest")
	}
	r.Attuned = false
	if UnattuneReason(r) == "" {
		t.Fatal("ended an attunement that does not exist")
	}
	if _, ok := DecodeItemRecord("x", []byte(`{"srd521_charges":"three"}`), true, true); ok {
		t.Fatal("decoded unreadable properties")
	}
}

// Dawn is 06:00 of each campaign day; second 0 is day 1, 00:00.
func TestDawnEvents(t *testing.T) {
	day := 86400
	for _, tc := range []struct {
		before, after int
		want          []string
	}{
		{0, 6*3600 - 1, nil},
		{0, 6 * 3600, []string{"dawn:1"}},
		{6 * 3600, 7 * 3600, nil},
		{23 * 3600, day + 7*3600, []string{"dawn:2"}},
		{5 * 3600, 2*day + 6*3600, []string{"dawn:1", "dawn:2", "dawn:3"}},
		{7 * 3600, 7 * 3600, nil},
	} {
		if got := DawnEvents(tc.before, tc.after); !slices.Equal(got, tc.want) {
			t.Errorf("%d..%d: %v, want %v", tc.before, tc.after, got, tc.want)
		}
	}
	history := []string{}
	for i := range 10 {
		history = RecordRecharge(history, string(rune('a'+i)))
	}
	if len(history) != rechargeHistory || history[len(history)-1] != "j" {
		t.Fatalf("history %v", history)
	}
}

func TestSpellOnClassList(t *testing.T) {
	for _, tc := range []struct {
		class, spell string
		want         bool
	}{
		{"bard", DetectMagicID, true},
		{"cleric", AidSpell, true},
		{"wizard", DetectMagicID, true},
		{"sorcerer", DetectMagicID, true},
		{"rogue", DetectMagicID, false},
		{"fighter", AidSpell, false},
		{"wizard", AidSpell, false},
	} {
		if got := SpellOnClassList(tc.class, tc.spell); got != tc.want {
			t.Errorf("%s %s: %v", tc.class, tc.spell, got)
		}
	}
}

func TestNormalCastMax(t *testing.T) {
	sheet := &CharacterSheet{Spellcasting: &Spellcasting{Spells: []Spell{{Playable: true, SlotLevels: []int{1, 2}}, {Playable: false, SlotLevels: []int{5}}}}}
	if got := NormalCastMax(sheet); got != 2 {
		t.Fatalf("got %d", got)
	}
	if NormalCastMax(&CharacterSheet{}) != 0 || NormalCastMax(nil) != 0 {
		t.Fatal("a non-caster casts")
	}
}

func TestDecodedEquipmentPosition(t *testing.T) {
	for id, want := range map[string]string{MissileWandID: "held", WandOfMagicDetectionID: "held", RingOfProtectionID: "worn", RingOfJumpingID: "worn", CloakOfProtectionID: "worn", GauntletsOfOgrePowerID: "worn", "torch": "", "": ""} {
		for _, owned := range []bool{true, false} {
			for _, equipped := range []bool{true, false} {
				r, ok := DecodeItemRecord("instance", []byte(`{"srd521_id":"`+id+`","held":true,"worn":true}`), owned, equipped)
				if !ok || r.Held != (owned && equipped && want == "held") || r.Worn != (owned && equipped && want == "worn") {
					t.Fatalf("%s owned %t equipped %t: %+v", id, owned, equipped, r)
				}
			}
		}
	}
}
