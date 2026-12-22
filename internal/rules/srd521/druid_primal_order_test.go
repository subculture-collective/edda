package srd521

import (
	"slices"
	"testing"
)

// #642: a Magician prepares one extra Druid cantrip outside the table's count,
// whatever its level, and adds its Wisdom modifier, at least +1, to
// Intelligence (Arcana) and Intelligence (Nature) checks and to no others.
func TestMagicianExtraCantripAndIntelligenceCheckBonus(t *testing.T) {
	order := func(name string, wisdom int, spells ...string) *featureBuild {
		g := druidCaster(resourceBuild(t, "druid", 3, 10), spells...)
		g.build.Abilities["wisdom"] = wisdom
		g.build.Features.PrimalOrder = name
		return g
	}
	skill := func(g *featureBuild, name string) (int, []string) {
		t.Helper()
		got, sources, err := CheckModifier(g.sheet(), Check{Kind: AbilityCheck, Ability: skillAbilities[name], Skill: name})
		if err != nil {
			t.Fatal(err)
		}
		return got.Value, sources
	}
	three := []string{GuidanceSpell, ResistanceSpell, "produce-flame"}

	// The table gives two cantrips at level 3; the third needs the Magician.
	if _, err := order("", 16, three...).project(); err == nil {
		t.Error("three cantrips with no order")
	}
	if _, err := order(PrimalOrderWarden, 16, three...).project(); err == nil {
		t.Error("three cantrips as a Warden")
	}
	magician := order(PrimalOrderMagician, 16, three...)
	sheet := magician.sheet()
	var projected []string
	for _, spell := range sheet.Spellcasting.Spells {
		projected = append(projected, spell.ID)
	}
	if !HasFeature(sheet, PrimalOrderMagician) || !slices.Equal(projected, append(slices.Clone(three), SpeakWithAnimalsSpell, FindFamiliarSpell)) {
		t.Fatalf("Magician: %+v, spells %v", sheet.Capabilities, projected)
	}
	// Only one extra: a fourth cantrip is refused, and the limit is not table-bound.
	if _, err := order(PrimalOrderMagician, 16, append(slices.Clone(three), "thorn-whip")...).project(); err == nil {
		t.Error("two extra cantrips")
	}

	// Wisdom 16 is +3, added to Arcana and Nature and nothing else.
	plain := order("", 16, three[:2]...)
	for _, name := range []string{"arcana", "nature", "history", "religion", "athletics", "insight"} {
		got, sources := skill(magician, name)
		base, _ := skill(plain, name)
		want := 0
		if name == "arcana" || name == "nature" {
			want = 3
		}
		if got-base != want || slices.Contains(sources, magicianSource) != (want != 0) {
			t.Errorf("%s: %d against %d without the order; sources %v", name, got, base, sources)
		}
	}
	// A Wisdom modifier below +1 still adds +1.
	low, base := order(PrimalOrderMagician, 8, three[:2]...), order("", 8, three[:2]...)
	if got, _ := skill(low, "nature"); got-func() int { v, _ := skill(base, "nature"); return v }() != 1 {
		t.Errorf("Wisdom 8: %d", got)
	}
	// The Warden is recorded, not played, and adds no cantrip or bonus.
	warden := order(PrimalOrderWarden, 16, three[:2]...)
	if sheet := warden.sheet(); !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == PrimalOrderWarden && !c.Playable }) || skillTotal(sheet, "arcana") != skillTotal(plain.sheet(), "arcana") {
		t.Errorf("Warden: %+v", sheet.Capabilities)
	}

	// Choosing: the extra cantrip is learned like the table's, once.
	b := magician.fresh()
	b.Casting.SpellCohort.Spells = slices.Clone(three[:2])
	next, c, err := ApplyDruidChoice(&b, 3, "learn-druid-cantrip/produce-flame")
	if err != nil || !slices.Equal(c.Added, []string{"produce-flame"}) {
		t.Fatalf("learn the Magician's cantrip: %+v %v", c, err)
	}
	if _, _, err := ApplyDruidChoice(next, 3, "learn-druid-cantrip/thorn-whip"); err == nil {
		t.Error("a second extra cantrip")
	}
	plainB := plain.fresh()
	if _, _, err := ApplyDruidChoice(&plainB, 3, "learn-druid-cantrip/produce-flame"); err == nil {
		t.Error("a third cantrip with no order")
	}

	// The order exists for the Druid only, and only these two.
	for name, edit := range map[string]func(*featureBuild){
		"another order": func(g *featureBuild) { g.build.Features.PrimalOrder = "protector" },
		"a Fighter's":   func(g *featureBuild) { g.build.Class, g.build.Features.PrimalOrder = "fighter", PrimalOrderMagician },
	} {
		g := resourceBuild(t, "druid", 3, 10)
		edit(g)
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected", name)
		}
	}
}
