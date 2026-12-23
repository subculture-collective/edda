package srd521

import (
	"slices"
	"testing"
)

// SRD 5.2.1 p. 77: 2 hours and 50 GP for each spell level; p. 244: DC 10 plus
// the spell's level.
func TestPlanScrollCopy(t *testing.T) {
	g := resourceBuild(t, "wizard", 11, 16)
	book := slices.Clone(g.build.Features.Spellbook.Book)
	var printed []WizardSpell
	for _, spell := range WizardSpellList() {
		if spell.Level >= 1 && spell.Level <= 6 && !slices.Contains(book, spell.ID) {
			printed = append(printed, spell)
		}
	}
	if len(printed) < 100 {
		t.Fatalf("%d spells to copy", len(printed))
	}
	for _, spell := range printed {
		c, err := PlanScrollCopy(&g.build, 11, spell.ID)
		if err != nil {
			t.Fatalf("%s: %v", spell.ID, err)
		}
		if want := (ScrollCopy{Spell: spell.ID, Name: spell.Name, Level: spell.Level, DC: 10 + spell.Level, Hours: 2 * spell.Level, PriceCP: int64(spell.Level) * 5000}); *c != want {
			t.Fatalf("%s: %+v", spell.ID, *c)
		}
	}
	for name, spell := range map[string]string{"a cantrip": "fire-bolt", "another class's spell": "cure-wounds", "above the Wizard's slots": "finger-of-death", "already in the book": book[0], "nothing": ""} {
		if c, err := PlanScrollCopy(&g.build, 11, spell); err == nil {
			t.Fatalf("%s: %+v", name, c)
		}
	}
	if !slices.Equal(g.build.Features.Spellbook.Book, book) {
		t.Fatal("planning changed the book")
	}
	if _, err := PlanScrollCopy(&resourceBuild(t, "sorcerer", 11, 16).build, 11, "fireball"); err == nil {
		t.Fatal("a Sorcerer copied a spell")
	}
	if _, err := PlanScrollCopy(nil, 11, "fireball"); err == nil {
		t.Fatal("nobody copied a spell")
	}
}
