package srd521

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func TestWallFacts(t *testing.T) {
	for _, tc := range []struct {
		spell, choice string
		want          WallFacts
	}{
		{WallOfForceSpell, WallDome, WallFacts{Around: true, Room: 20, Force: true, Lasts: true}},
		{WallOfForceSpell, WallFlat, WallFacts{Room: 20, Force: true, Lasts: true}},
		{ForcecageSpell, CageBars, WallFacts{Around: true, Bars: true, Room: 20, Force: true, Lasts: true, Huge: true}},
		{ForcecageSpell, CageBox, WallFacts{Around: true, Room: 10, Force: true, Lasts: true}},
		{WallOfStoneSpell, StoneThick, WallFacts{Opaque: true, Huge: true, Room: 20, AC: 15, HP: 180, Immune: []string{"poison", "psychic"}, Stays: true}},
		{WallOfStoneSpell, StoneThin, WallFacts{Opaque: true, Huge: true, Room: 20, AC: 15, HP: 90, Immune: []string{"poison", "psychic"}, Stays: true}},
		{WallOfIceSpell, WallDome, WallFacts{Around: true, Opaque: true, Room: 20, AC: 12, HP: 30, Immune: []string{"cold", "poison", "psychic"}, Vulnerable: "fire"}},
		{ResilientSphereSpell, "", WallFacts{Around: true, Rolls: true, Force: true}},
		{PrismaticWallSpell, WallFlat, WallFacts{Opaque: true, Layered: true, Room: 30, AC: 10}},
		{PrismaticWallSpell, WallGlobe, WallFacts{Around: true, Opaque: true, Layered: true, Room: 30, AC: 10}},
	} {
		got, ok := WallByID(tc.spell, tc.choice)
		immune := slices.Equal(got.Immune, tc.want.Immune)
		if got.Immune, tc.want.Immune = nil, nil; !ok || !immune || !equalWalls(got, tc.want) {
			t.Errorf("%s %s: %+v, want %+v", tc.spell, tc.choice, got, tc.want)
		}
		if !MakesWall(tc.spell) {
			t.Errorf("%s makes no wall", tc.spell)
		}
	}
	for _, spell := range []string{WallOfForceSpell, ForcecageSpell, WallOfStoneSpell, WallOfIceSpell, WallOfFireSpell} {
		if _, ok := WallByID(spell, "tower"); ok {
			t.Errorf("%s has a tower", spell)
		}
	}
	if MakesWall(WallOfFireSpell) {
		t.Error("a Wall of Fire keeps nobody apart")
	}
}

func equalWalls(a, b WallFacts) bool {
	return a.Around == b.Around && a.Bars == b.Bars && a.Rolls == b.Rolls && a.Opaque == b.Opaque && a.Room == b.Room && a.AC == b.AC && a.HP == b.HP &&
		a.Vulnerable == b.Vulnerable && a.Force == b.Force && a.Lasts == b.Lasts && a.Huge == b.Huge && a.Stays == b.Stays && a.Layered == b.Layered
}

func TestWallTakesDamage(t *testing.T) {
	ice, _ := WallByID(WallOfIceSpell, WallFlat)
	stone, _ := WallByID(WallOfStoneSpell, StoneThick)
	force, _ := WallByID(WallOfForceSpell, WallFlat)
	for _, tc := range []struct {
		wall   WallFacts
		damage string
		want   int
	}{
		{ice, "fire", 20}, {ice, "Fire", 20}, {ice, "slashing", 10}, {ice, "cold", 0}, {ice, "poison", 0}, {ice, "psychic", 0},
		{stone, "fire", 10}, {stone, "bludgeoning", 10}, {stone, "poison", 0}, {stone, "psychic", 0}, {force, "force", 0},
	} {
		if got := tc.wall.Takes(10, tc.damage); got != tc.want {
			t.Errorf("10 %s damage to a wall with %d Hit Points: %d, want %d", tc.damage, tc.wall.HP, got, tc.want)
		}
	}
}

// A higher slot adds 2d6 to the damage of the ice and 1d6 to that of the frigid air.
func TestWallOfIceDamage(t *testing.T) {
	for slot, want := range map[int][2]int{6: {10, 5}, 7: {12, 6}, 9: {16, 8}} {
		cuts, air := WallCuts(slot), FrigidAir(slot)
		if cuts.Damage[0] != (DamageDice{"cold", want[0], 6}) || air.Damage[0] != (DamageDice{"cold", want[1], 6}) || !cuts.Half || !air.Half || cuts.Ability != "dexterity" || air.Ability != "constitution" {
			t.Errorf("level %d: %+v %+v", slot, cuts, air)
		}
		if text := wallEffect(WallOfIceSpell, WallFlat, slot); !strings.Contains(text, fmt.Sprintf("takes %dd6 Cold damage, or half as much on a success. Each", want[0])) || !strings.Contains(text, fmt.Sprintf("takes %dd6 Cold damage, or half as much on a success.", want[1])) {
			t.Errorf("level %d reads %q", slot, text)
		}
	}
}

// Every way to cast a wall has its own question and text.
func TestWallChoices(t *testing.T) {
	checks := map[string]bool{}
	for _, s := range wallSpells {
		spell, ok := StorySpellByID(s.ID)
		if !ok || !spell.Wall || spell.Asks == "" || len(wallChoices(s.ID)) != 2 {
			t.Fatalf("%s: %+v", s.ID, spell)
		}
		for _, c := range wallChoices(s.ID) {
			if spell.WallCheck(c.ID) == "" || !strings.Contains(spell.WallCheck(c.ID), " feet") {
				t.Errorf("%s %s asks %q", s.ID, c.ID, spell.WallCheck(c.ID))
			}
			checks[spell.WallCheck(c.ID)] = true
		}
	}
	if len(checks) != 9 {
		t.Errorf("%d questions; only the thicknesses of a Wall of Stone share one", len(checks))
	}
}

func TestDamageTypeIDs(t *testing.T) {
	want := []string{"acid", "bludgeoning", "cold", "fire", "force", "lightning", "necrotic", "piercing", "poison", "psychic", "radiant", "slashing", "thunder"}
	if got := DamageTypeIDs(); !slices.Equal(got, want) {
		t.Errorf("%v", got)
	}
}
