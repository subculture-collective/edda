package srd521

import (
	"slices"
	"testing"
)

// An item offers a spell with its printed options at its own level. A Ritual,
// a feature's free casting and a live spell's later uses stay with the caster.
func TestItemSpellOffersThePrintedOptions(t *testing.T) {
	fireball, ok := ItemSpell("fireball", 5)
	if !ok || !slices.Equal(fireball.SlotLevels, []int{5}) || len(fireball.Choices) != 0 || fireball.ChoiceRequired || !fireball.Playable {
		t.Errorf("Fireball: %+v", fireball)
	}
	if bolt, ok := ItemSpell("fire-bolt", 0); !ok || len(bolt.SlotLevels) != 0 {
		t.Errorf("Fire Bolt: %+v", bolt)
	}
	for _, id := range []string{DetectMagicID, VampiricTouchSpell, EldritchBlastSpell} {
		if s, ok := ItemSpell(id, 3); !ok || len(s.Choices) != 0 {
			t.Errorf("%s offers %+v", id, s.Choices)
		}
	}
	for _, spell := range listedSpells() {
		s, ok := ItemSpell(spell.ID, spell.Level)
		if ok != (ItemCastGap(spell.ID) == "") {
			t.Errorf("%s: %v with gap %q", spell.ID, ok, ItemCastGap(spell.ID))
		}
		for _, o := range s.Choices {
			if laterChoice(o.ID) || IsRitualChoice(o.ID) || FreeCast(o.ID) {
				t.Errorf("%s offers %s", spell.ID, o.ID)
			}
		}
		if ok && s.ChoiceRequired && len(s.Choices) == 0 {
			t.Errorf("%s needs a choice and offers none", spell.ID)
		}
	}
	for _, id := range []string{ShieldSpell, BlessSpell, DetectThoughtsSpell, "wish", "no-such-spell"} {
		if _, ok := ItemSpell(id, 1); ok {
			t.Errorf("an item casts %s", id)
		}
	}
}

// The item's values replace the caster's for its own spell only, and a live
// spell keeps them for its later uses.
func TestBindItemCastingKeepsTheItemsValues(t *testing.T) {
	b := &Build{Casting: &CastingBuild{}}
	sheet := &CharacterSheet{Spellcasting: &Spellcasting{Ability: "wisdom"}}
	scroll := ScrollCasting(ScrollRequest{Spell: "fireball", Level: 3})
	if scroll.SaveDC != 15 || scroll.Attack != 7 || scroll.Level != 3 || scroll.CasterLevel != 0 {
		t.Fatalf("a level 3 scroll: %+v", scroll)
	}
	BindItemCasting(b, sheet, "fireball", scroll)
	if itemCastingOf(b, "fireball") != scroll || itemCastingOf(b, "lightning-bolt") != nil || sheet.Spellcasting.Item != scroll {
		t.Error("the scroll is not bound to its own spell")
	}
	spell, _ := CohortSpellByID("fireball")
	for name, c := range map[string]struct {
		choice string
		slot   int
		ok     bool
	}{"its level": {"", 3, true}, "another level": {"", 4, false}, "a Ritual": {"ritual", 3, false}, "a later use": {CohortRepeat, 3, false}} {
		if reason := scroll.accessReason(spell, c.choice, c.slot); (reason == "") != c.ok {
			t.Errorf("%s: %q", name, reason)
		}
	}

	b.Casting.Concentration = &Concentration{Spell: VampiricTouchSpell, CastSlotLevel: 3, ItemDC: 15, ItemAttack: 7}
	BindItemCasting(b, sheet, VampiricTouchSpell+":"+CohortRepeat, nil)
	later := itemCastingOf(b, VampiricTouchSpell)
	if later == nil || !later.Later || later.Attack != 7 || later.LaterDC() != 15 || later.slot() != 0 {
		t.Errorf("a later use: %+v", later)
	}
	if b.Casting.Concentration.SaveDCFor(VampiricTouchSpell, 12) != 15 || b.Casting.Concentration.SaveDCFor("web", 12) != 12 {
		t.Error("later saves lose the item's DC")
	}
	// Casting the spell again from a slot is the caster's own.
	BindItemCasting(b, sheet, VampiricTouchSpell, nil)
	if b.Casting.Item != nil || sheet.Spellcasting.Item != nil {
		t.Error("the caster's own casting kept the item")
	}
	b.Casting.Concentration.ItemDC = 0
	BindItemCasting(b, sheet, VampiricTouchSpell+":"+CohortRepeat, nil)
	if b.Casting.Item != nil {
		t.Error("the caster's own live spell found an item")
	}
}

// The later uses of an item's spell join the sheet's own entry, or one of
// their own for a caster who doesn't have the spell.
func TestAddItemFollowUps(t *testing.T) {
	sheet := func(c *Concentration, spells ...Spell) *CharacterSheet {
		return &CharacterSheet{Concentration: c, Spellcasting: &Spellcasting{Spells: spells}}
	}
	live := &Concentration{Spell: VampiricTouchSpell, CastSlotLevel: 3, ItemDC: 15, ItemAttack: 7}
	s := sheet(live)
	AddItemFollowUps(s)
	if len(s.Spellcasting.Spells) != 1 || !s.Spellcasting.Spells[0].GrantedAction || len(s.Spellcasting.Spells[0].SlotLevels) != 0 || s.Spellcasting.Spells[0].Choices[0].ID != CohortRepeat {
		t.Errorf("alone: %+v", s.Spellcasting.Spells)
	}
	own := Spell{ID: VampiricTouchSpell, Prepared: true, SlotLevels: []int{3}, Choices: []SpellChoice{{ID: CohortRepeat}}}
	s = sheet(live, own)
	AddItemFollowUps(s)
	if len(s.Spellcasting.Spells) != 1 || len(s.Spellcasting.Spells[0].Choices) != 1 || !s.Spellcasting.Spells[0].Prepared {
		t.Errorf("with the spell: %+v", s.Spellcasting.Spells)
	}
	for name, c := range map[string]*Concentration{
		"nothing held":        nil,
		"the caster's own":    {Spell: VampiricTouchSpell, CastSlotLevel: 3},
		"a spell with no use": {Spell: "haste", CastSlotLevel: 3, ItemDC: 15},
	} {
		s := sheet(c)
		if AddItemFollowUps(s); len(s.Spellcasting.Spells) != 0 {
			t.Errorf("%s: %+v", name, s.Spellcasting.Spells)
		}
	}
	AddItemFollowUps(&CharacterSheet{Concentration: live})
}
