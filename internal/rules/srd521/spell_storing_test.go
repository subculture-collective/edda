package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// #2357 I30 and I48: the sizes of the two items that store spells are the catalogue's.
func TestSpellStoresMatchTheCatalogue(t *testing.T) {
	for id, want := range map[string]int{RingOfSpellStoringID: 5, ReserveStoneID: 4, "ioun-stone/mastery": 0, WellOfManyWorldsID: 0} {
		if got := SpellStoreSize(id); got != want {
			t.Errorf("%s holds %d levels", id, got)
		}
	}
	for family, variant := range map[string]string{RingOfSpellStoringID: "standard", IounStoneID: "reserve"} {
		m, ok := ReadMagicItem(magicRecord(t, family, variant, "", true))
		if !ok || !m.StoresSpells() || !strings.Contains(m.Gives(), "it holds no spell now") {
			t.Errorf("%s: %t %q", family, ok, m.Gives())
		}
	}
}

// Every spell of levels 1 to 5 goes into a ring and comes out of it with the values of
// whoever cast it.
func TestEverySpellIsStoredAndCastAgain(t *testing.T) {
	seen := 0
	for _, listed := range listedSpells() {
		spell, ok := itemSpellRecord(listed.ID)
		if !ok || spell.Level < 1 || spell.Level > 5 {
			continue
		}
		seen++
		ring := ItemFacts{ID: RingOfSpellStoringID, Owned: true, Worn: true, Attuned: true}
		if reason := StoreReason(ring, spell, 5); reason != "" {
			t.Errorf("%s: %s", spell.ID, reason)
			continue
		}
		if own, reason := StorableSpell(spell.ID); reason != "" || own.ID != spell.ID {
			t.Errorf("%s: %s", spell.ID, reason)
		}
		ring.Stored = []StoredSpell{{Spell: spell.ID, Level: 5, SaveDC: 19, Attack: 11, Ability: "wisdom", Modifier: 5}}
		raw, err := json.Marshal(ring.Stored)
		if err != nil {
			t.Fatal(err)
		}
		if read, ok := decodeStored(RingOfSpellStoringID, raw); !ok || !slices.Equal(read, ring.Stored) {
			t.Errorf("%s: %+v", spell.ID, read)
		}
		casting, reason := SpellItemCasting(ring, spell, 0)
		if reason != "" || casting.Level != 5 || casting.SaveDC != 19 || casting.Attack != 11 || casting.Stored == nil || casting.Charges != 0 {
			t.Errorf("%s: %+v %s", spell.ID, casting, reason)
			continue
		}
		if listed := SpellItemSpells(ring); len(listed) != 1 || listed[0].ID != spell.ID || !slices.Equal(listed[0].SlotLevels, []int{5}) {
			t.Errorf("%s: %+v", spell.ID, listed)
		}
		// Whatever has a price is found among the caster's things.
		need := spell.ComponentNeed()
		if pieces, _ := SpellPieces(spell.ID); need.Consumed && len(pieces) == 0 && !slices.Contains([]string{GentleReposeSpell, IllusoryScriptSpell}, spell.ID) {
			t.Errorf("%s uses up something that nobody looks for", spell.ID)
		}
	}
	if seen < 200 {
		t.Fatalf("only %d spells", seen)
	}
}

func TestStoreReason(t *testing.T) {
	fireball, _ := itemSpellRecord(FireballSpell)
	light, _ := itemSpellRecord(LightSpell)
	heal, _ := itemSpellRecord("heal")
	held := func(levels ...int) (out []StoredSpell) {
		for _, level := range levels {
			out = append(out, StoredSpell{Spell: "shield", Level: level, SaveDC: 13, Ability: "intelligence"})
		}
		return out
	}
	for _, c := range []struct {
		id     string
		stored []StoredSpell
		spell  CohortSpell
		slot   int
		want   string
	}{
		{RingOfSpellStoringID, nil, fireball, 5, ""},
		{RingOfSpellStoringID, held(1, 1), fireball, 3, ""},
		{RingOfSpellStoringID, held(1, 2), fireball, 3, "has room for 2 levels more, so a spell cast at level 3 would be lost"},
		{RingOfSpellStoringID, held(4), fireball, 3, "room for 1 level more"},
		{RingOfSpellStoringID, held(3, 2), fireball, 3, "is full"},
		{RingOfSpellStoringID, nil, fireball, 6, "at level 5 or lower"},
		{RingOfSpellStoringID, nil, heal, 6, "at level 5 or lower"},
		{ReserveStoneID, nil, fireball, 5, "at level 4 or lower"},
		{RingOfSpellStoringID, nil, light, 0, "no cantrip"},
		{AmuletOfThePlanesID, nil, fireball, 3, "stores no spells"},
	} {
		got := StoreReason(ItemFacts{ID: c.id, Owned: true, Stored: c.stored}, c.spell, c.slot)
		if c.want == "" && got != "" || !strings.Contains(got, c.want) {
			t.Errorf("%s in the %s with %v: %q", c.spell.ID, c.id, c.stored, got)
		}
	}
	for entry, want := range map[string]string{"fireball+subtle-spell": "Metamagic", "chromatic-orb:fire": "Name only the spell", WellOfManyWorldsID: "Choose one of your spells", "nonsense": "Choose one of your spells", "cleric-bless": "", "light": "no cantrip", "paladin-bless": ""} {
		if spell, reason := StorableSpell(entry); !strings.Contains(reason, want) || want == "" && (reason != "" || spell.ID != BlessSpell) {
			t.Errorf("%s: %+v %q", entry, spell.ID, reason)
		}
	}
}

// A record that no casting could have made is no record.
func TestDecodeStored(t *testing.T) {
	for raw, ok := range map[string]bool{
		"": true,
		`[{"spell":"fireball","level":3,"save_dc":15,"attack":7,"ability":"intelligence","modifier":4}]`:                                                                                        true,
		`[{"spell":"bless","level":1,"save_dc":13,"attack":5,"ability":"wisdom","modifier":3},{"spell":"cure-wounds","level":4,"save_dc":13,"attack":5,"ability":"wisdom","modifier":3}]`:       true,
		`[{"spell":"cure-wounds","level":2,"save_dc":13,"attack":5,"ability":"wisdom","modifier":3},{"spell":"cure-wounds","level":4,"save_dc":13,"attack":5,"ability":"wisdom","modifier":3}]`: false,
		`[{"spell":"fireball","level":2,"save_dc":15,"attack":7,"ability":"intelligence","modifier":4}]`:                                                                                        false,
		`[{"spell":"light","level":0,"save_dc":15,"attack":7,"ability":"intelligence","modifier":4}]`:                                                                                           false,
		`[{"spell":"fireball","level":3,"save_dc":0,"attack":7,"ability":"intelligence","modifier":4}]`:                                                                                         false,
		`[{"spell":"fireball","level":3,"save_dc":15,"attack":7,"ability":"luck","modifier":4}]`:                                                                                                false,
		fmt.Sprintf(`[{"spell":%q,"level":3,"save_dc":15,"attack":7,"ability":"wisdom","modifier":4}]`, WellOfManyWorldsID):                                                                     false,
		`{}`: false,
	} {
		if _, got := decodeStored(RingOfSpellStoringID, []byte(raw)); got != ok {
			t.Errorf("%s: %t", raw, got)
		}
	}
}

// A found item holds spells with the values of a Spell Scroll of their level.
func TestFoundSpells(t *testing.T) {
	stored, err := FoundSpells(RingOfSpellStoringID, nil, []string{"Fireball (level 4)", "bless"})
	want := []StoredSpell{{Spell: FireballSpell, Level: 4, SaveDC: 15, Attack: 7, Ability: "intelligence", Modifier: 4}, {Spell: BlessSpell, Level: 1, SaveDC: 13, Attack: 5, Ability: "wisdom", Modifier: 3}}
	if err != nil || !slices.Equal(stored, want) {
		t.Fatalf("%+v %v", stored, err)
	}
	if got := holdsText(RingOfSpellStoringID, stored); got != "it holds Fireball (level 4), Bless (level 1) and is full" {
		t.Error(got)
	}
	if got := holdsText(RingOfSpellStoringID, stored[:1]); got != "it holds Fireball (level 4), with room for 1 level more" {
		t.Error(got)
	}
	for names, want := range map[string]string{
		"Fireball (level 2)": "is a level 3 spell", "Fireball (quickly)": "name the spell with its level", "Fnord": "isn't an SRD spell",
		"Heal": "at level 5 or lower", "Light": "no cantrip", "Fireball,Fireball": "room for 2 levels more",
	} {
		if _, err := FoundSpells(RingOfSpellStoringID, nil, strings.Split(names, ",")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", names, err)
		}
	}
}
