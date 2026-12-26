package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// Every spell on the list is one that Edda plays, once, and the player reads a name.
func TestImmunitySpellsArePlayed(t *testing.T) {
	all := ImmunitySpells()
	if len(all) != len(immunitySpells) || !slices.IsSortedFunc(all, func(a, b SpellChoice) int { return strings.Compare(a.Label, b.Label) }) {
		t.Fatalf("%d of %d spells, or out of order", len(all), len(immunitySpells))
	}
	seen := map[string]bool{}
	for _, c := range all {
		if spell := mustCohort(t, c.ID); spell.Label != c.Label || seen[c.ID] || !CanShut(c.ID) {
			t.Errorf("%s: %q, twice: %v", c.ID, c.Label, seen[c.ID])
		}
		seen[c.ID] = true
	}
	if CanShut(FlySpell) || CanShut("") {
		t.Fatal("a spell off the list")
	}
}

func TestWishedImmunity(t *testing.T) {
	for want, w := range map[string]WishedImmunity{
		"Fireball":                     {Spell: FireballSpell},
		"“the breath of a red dragon”": {Effect: "the breath of a red dragon"},
	} {
		if !w.Valid() || w.Text() != want {
			t.Errorf("%+v: %v %q", w, w.Valid(), w.Text())
		}
	}
	for _, w := range []WishedImmunity{{}, {Spell: FlySpell}, {Effect: " "}, {Spell: FireballSpell, Effect: "fire"}, {Effect: strings.Repeat("a", 401)}} {
		if w.Valid() {
			t.Errorf("%+v is valid", w)
		}
	}
}

// An immunity holds for 8 hours from its Wish, and a record that says otherwise is refused.
func TestDecodeSpellImmunities(t *testing.T) {
	record := func(all ...SpellImmunity) []byte {
		raw, err := json.Marshal(map[string]any{SpellImmunitiesKey: all})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	fire := SpellImmunity{WishedImmunity: WishedImmunity{Spell: FireballSpell}, CastID: "a", CasterID: "w", StartedAt: 100, ExpiresAt: 100 + WishImmunitySeconds}
	breath := SpellImmunity{WishedImmunity: WishedImmunity{Effect: "dragon breath"}, CastID: "b", CasterID: "w", StartedAt: 200, ExpiresAt: 200 + WishImmunitySeconds}
	raw := record(fire, breath)
	for now, want := range map[int]string{99: "", 100: "Fireball", 200: "Fireball; “dragon breath”", 100 + 8*3600: "“dragon breath”", 200 + 8*3600: ""} {
		all, err := DecodeSpellImmunities(raw, now)
		if err != nil {
			t.Fatal(err)
		}
		w := ShutWards(all)
		if w.Immunities() != want || w.Shuts(FireballSpell) != strings.Contains(want, "Fireball") || w.Shuts("") || w.Shuts(FireBoltSpell) {
			t.Errorf("at %d: %q, want %q", now, w.Immunities(), want)
		}
	}
	long := fire
	long.ExpiresAt++
	nameless := fire
	nameless.CastID = ""
	for _, bad := range []SpellImmunity{long, nameless, {CastID: "c", ExpiresAt: WishImmunitySeconds}} {
		if _, err := DecodeSpellImmunities(record(bad), 0); err == nil {
			t.Errorf("%+v was read", bad)
		}
	}
	if all, err := DecodeSpellImmunities(nil, 0); err != nil || all != nil {
		t.Fatalf("%v %v", all, err)
	}
}

// The conditions of a spell that the creature is immune to stay on record without acting.
// Lying on the ground is no magic.
func TestSpellImmunitySuppressesConditions(t *testing.T) {
	w := ShutWards([]SpellImmunity{{WishedImmunity: WishedImmunity{Spell: HoldPersonSpell}}, {WishedImmunity: WishedImmunity{Spell: SleepSpell}}})
	c := Conditions{Instances: []ConditionInstance{
		{ID: "held", Condition: ConditionParalyzed, Source: SourceID(HoldPersonSpell)},
		{ID: "down", Condition: ConditionProne, Source: SourceID(SleepSpell)},
		{ID: "blind", Condition: ConditionBlinded, Source: SourceID(BlindnessDeafnessSpell)},
	}}
	for name, out := range map[string]Conditions{"wards": w.Suppress(c), "fight": c.Quell(false, w)} {
		if out.Has(ConditionParalyzed) || !out.Has(ConditionProne) || !out.Has(ConditionBlinded) {
			t.Errorf("%s: %+v", name, out)
		}
	}
	if back := c.Quell(false, w).Quell(false, Wards{}); !back.Has(ConditionParalyzed) {
		t.Error("the condition never comes back")
	}
	if field := c.Quell(true, Wards{}); field.Has(ConditionParalyzed) || field.Has(ConditionBlinded) || !field.Has(ConditionProne) {
		t.Errorf("an Antimagic Field: %+v", field)
	}
}
