package srd521

import (
	"slices"
	"strings"
	"testing"
)

func TestShapeSpellLimits(t *testing.T) {
	for _, x := range []struct {
		spell, form string
		level       int
		want        string
	}{
		{ShapechangeSpell, "wyvern", 17, ""},
		{ShapechangeSpell, "adult-red-dragon", 17, ""},
		{ShapechangeSpell, "adult-gold-dragon", 17, ""},
		{ShapechangeSpell, "ancient-black-dragon", 20, "has Challenge Rating 21, and yours can be 20 at most"},
		{ShapechangeSpell, "lich", 20, "an Undead"},
		{ShapechangeSpell, "stone-golem", 20, "a Construct"},
		{ShapechangeSpell, "swarm-of-bats", 20, "many creatures"},
		{AnimalShapesSpell, "elephant", 20, "larger than Large"},
		{AnimalShapesSpell, "polar-bear", 15, ""},
		{AnimalShapesSpell, "wyvern", 20, "no Beast"},
		{AnimalShapesSpell, "swarm-of-bats", 20, "many creatures"},
	} {
		f, err := ShapeFormRecord(x.form)
		if err != nil {
			t.Fatal(err)
		}
		if got := ShapeReason(x.spell, f, x.level); (got == "") != (x.want == "") || !strings.Contains(got, x.want) {
			t.Errorf("%s into %s: %q, want %q", x.spell, x.form, got, x.want)
		}
	}
	if f, err := ShapeNamed(ShapechangeSpell, " Stone Giant ", 17); err != nil || f.Slug != "stone-giant" {
		t.Errorf("%q, %v", f.Slug, err)
	}
	if _, err := ShapeNamed(ShapechangeSpell, "Dream Horse", 17); err == nil {
		t.Error("a Dream Horse has a shape")
	}
	if names := ShapeNames(AnimalShapesSpell, 15); !slices.Contains(names, "Polar Bear") || slices.Contains(names, "Mammoth") || slices.Contains(names, "Wyvern") {
		t.Errorf("Animal Shapes offers %v", names)
	}
}

// Shapechange leaves the caster its mind, its proficiencies, its spells and its gear.
// Animal Shapes leaves a creature only its mind.
func TestShapeSpellSheets(t *testing.T) {
	own, giant, stats := shapedInto(t, "Human Cleric", "Acolyte", ShapechangeSpell, "stone-giant")
	f, _ := ShapeFormRecord("stone-giant")
	if giant.Abilities["strength"].Score != f.Monster.Abilities["str"].Score || giant.Abilities["wisdom"].Score != own.Abilities["wisdom"].Score || giant.Defenses["armor-class"].Value != f.Monster.AC {
		t.Errorf("%+v, AC %d", giant.Abilities, giant.Defenses["armor-class"].Value)
	}
	if giant.Skills["religion"].Value != own.Skills["religion"].Value || SpellSaveDC(giant) != SpellSaveDC(own) || len(giant.Spellcasting.Spells) != len(own.Spellcasting.Spells) {
		t.Errorf("Religion %d, %d spells", giant.Skills["religion"].Value, len(giant.Spellcasting.Spells))
	}
	b := readBuild(stats)
	if !Shifted(b, 0) || GearAway(b, 0) || CharacterSize(stats) != f.Monster.Sizes[0] || HasSpeciesTrait(giant, "resourceful") {
		t.Errorf("size %q", CharacterSize(stats))
	}
	own, wolf, stats := shapedInto(t, "Human Cleric", "Acolyte", AnimalShapesSpell, "dire-wolf")
	if wolf.Abilities["wisdom"].Score != own.Abilities["wisdom"].Score || wolf.Abilities["strength"].Score != 17 || len(wolf.Spellcasting.Spells) != 0 || !GearAway(readBuild(stats), 0) {
		t.Errorf("%+v", wolf.Abilities)
	}
	if !slices.ContainsFunc(wolf.Capabilities, func(c Capability) bool { return c.ID == OwnShape }) || slices.ContainsFunc(giant.Capabilities, func(c Capability) bool { return c.ID == OwnShape }) {
		t.Errorf("%+v", wolf.Capabilities)
	}
}

// Only the Spellcasting feature is left under Shapechange, so what other features cast
// without a slot waits.
func TestShapechangedCasterNeedsASlot(t *testing.T) {
	b := &Build{Class: "wizard", Polymorph: &Polymorphed{Spell: ShapechangeSpell}}
	shield, _ := CohortSpellByID(ShieldSpell)
	const want = "In your shape you keep only your Spellcasting feature."
	for _, choice := range []string{CohortMastery, CohortSignature, CohortIntervention} {
		if got := CohortAccessReasonAt(b, 20, shield, choice, 0); !strings.HasPrefix(got, want) {
			t.Errorf("%s: %q", choice, got)
		}
	}
	if got := CohortAccessReasonAt(b, 20, shield, "", 1); strings.HasPrefix(got, want) {
		t.Error(got)
	}
}

// A creature that Animal Shapes turns keeps its own mind, and one under Polymorph doesn't.
func TestAnimalShapesKeepsACreaturesMind(t *testing.T) {
	own, _, err := FoeRecord(FoeWight)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := ShapeFormRecord("owl")
	for spell, want := range map[string]int{AnimalShapesSpell: own.Abilities["int"].Score, "": f.Monster.Abilities["int"].Score} {
		block, err := (&Polymorphed{Spell: spell, Form: "owl", Revision: f.Revision}).Block(own)
		if err != nil {
			t.Fatal(err)
		}
		m, err := block.Record()
		if err != nil || m.Abilities["int"].Score != want || m.Abilities["dex"].Score != f.Monster.Abilities["dex"].Score || m.Type != "undead" {
			t.Errorf("%q: Intelligence %d, want %d; %v", spell, m.Abilities["int"].Score, want, err)
		}
	}
}
