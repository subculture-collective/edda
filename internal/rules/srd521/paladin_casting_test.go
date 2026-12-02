package srd521

import (
	"slices"
	"testing"
)

// paladinCaster gives a class feature Paladin the cast entitlement with every
// component available.
func paladinCaster(g *featureBuild, spells ...string) *featureBuild {
	g.build.Casting = &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: PaladinCastProfile, Entitled: true, Spells: spells}}
	return g
}

// #855: a Paladin casts with Charisma from its half caster slots. Charisma 16
// at Proficiency Bonus +2 gives save DC 13 and spell attack +5.
func TestPaladinCastsWithCharismaFromItsOwnSlots(t *testing.T) {
	g := paladinCaster(paladinBuild(t, 5, 16), CureWoundsSpell, DetectMagicID, AidSpell)
	sheet := g.sheet()
	if !IsSpellCohortFixture(sheet) || sheet.Spellcasting.Ability != "charisma" || sheet.Spellcasting.Modifier.Value != 3 {
		t.Fatalf("spellcasting: %+v", sheet.Spellcasting)
	}
	if !HasFeature(sheet, FeaturePaladinSpellcasting) {
		t.Fatal("Spellcasting is not playable")
	}
	if s := spellNamed(sheet, AidSpell); s == nil || !s.Prepared || !slices.Equal(s.SlotLevels, []int{2}) || !s.ComponentsAvailable {
		t.Fatalf("Aid entry: %+v", s)
	}
	level2 := paladinCaster(paladinBuild(t, 2, 16), CureWoundsSpell).sheet()
	if dc, attack := 8+level2.Proficiency.Value+level2.Spellcasting.Modifier.Value, level2.Proficiency.Value+level2.Spellcasting.Modifier.Value; dc != 13 || attack != 5 {
		t.Fatalf("DC %d attack %d", dc, attack)
	}
	// Wisdom is not the casting ability.
	g.build.Abilities["wisdom"] = 20
	if sheet := g.sheet(); sheet.Spellcasting.Ability != "charisma" || sheet.Spellcasting.Modifier.Value != 3 {
		t.Fatalf("Wisdom adapter: %+v", sheet.Spellcasting)
	}
	g.build.Abilities["wisdom"] = 12

	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, CureWoundsSpell, 1, "cast-1", 100)
	if err != nil || r.SlotLevel != 1 || r.SlotsBefore != 6 || r.SlotsAfter != 5 || !slices.Equal(b.Features.SlotsSpent, []int{1}) {
		t.Fatalf("Cure Wounds: %+v %v %v", r, err, b.Features.SlotsSpent)
	}
	// An upcast spends the higher slot only.
	b = g.fresh()
	if r, err = BeginCohortCast(&b, sheet, CureWoundsSpell, 2, "cast-2", 100); err != nil || !slices.Equal(b.Features.SlotsSpent, []int{0, 1}) {
		t.Fatalf("upcast: %+v %v %v", r, err, b.Features.SlotsSpent)
	}
	// A prepared Ritual spell casts as a Ritual with no slot, 10 minutes longer.
	b = g.fresh()
	if r, err = BeginCohortCast(&b, sheet, DetectMagicID+":"+CohortRitual, 0, "cast-3", 100); err != nil || r.SlotLevel != 0 || r.TimeAfter != 706 || b.Features.SlotsSpent != nil {
		t.Fatalf("ritual: %+v %v", r, err)
	}
	for _, c := range []struct {
		name, entry string
		slot        int
	}{
		{"unprepared", RevivifySpell, 3},
		{"no slot of that level", AidSpell, 3},
		{"below its level", AidSpell, 1},
		{"a Ritual upcast", DetectMagicID + ":" + CohortRitual, 1},
		{"no Ritual tag", CureWoundsSpell + ":" + CohortRitual, 0},
		{"Mastery is Wizard only", CureWoundsSpell + ":" + CohortMastery, 1},
		{"Signature is Wizard only", CureWoundsSpell + ":" + CohortSignature, 3},
		{"not a cohort spell", "bless-everyone", 1},
	} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, c.entry, c.slot, "cast-x", 100); err == nil {
			t.Errorf("%s: %s at %d cast", c.name, c.entry, c.slot)
		}
	}
	// Spent level 1 slots refuse another level 1 cast.
	g.build.Features.SlotsSpent = []int{4}
	b = g.fresh()
	if _, err := BeginCohortCast(&b, g.sheet(), CureWoundsSpell, 1, "cast-y", 100); err == nil {
		t.Error("cast without a slot")
	}
}

func TestPaladinCastEntitlementNegatives(t *testing.T) {
	for name, tc := range map[string]struct {
		level  int
		spells []string
		edit   func(*featureBuild)
	}{
		"not on the Paladin list":  {5, []string{SacredFlameSpell}, nil},
		"a Cleric-only spell":      {5, []string{MassHealingWord}, nil},
		"a repeat":                 {5, []string{CureWoundsSpell, CureWoundsSpell}, nil},
		"above its slots":          {5, []string{RevivifySpell}, nil},
		"too many prepared":        {1, []string{CureWoundsSpell, DetectMagicID, DetectEvilGoodSpell}, nil},
		"not a cohort spell":       {5, []string{"command-everything"}, nil},
		"the Cleric profile":       {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Profile = SpellCohortProfile }},
		"the arcane profile":       {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Profile = ArcaneCastProfile }},
		"not entitled":             {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Entitled = false }},
		"a saved cohort slot":      {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Slots[0] = 1 }},
		"a Warding Bond":           {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Bond = &WardingBondLink{} }},
		"another casting field":    {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.Prepared = true }},
		"a Sorcerer's entitlement": {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Class = "fighter" }},
	} {
		g := paladinCaster(paladinBuild(t, tc.level, 16), tc.spells...)
		if tc.edit != nil {
			tc.edit(g)
		}
		if _, err := g.project(); err == nil {
			t.Errorf("%s: projected", name)
		}
	}
	// Other classes of the class feature fixture cast nothing.
	for _, class := range []string{"fighter", "bard", "ranger"} {
		g := resourceBuild(t, class, 5, 16)
		g.build.Casting = &CastingBuild{SpellCohort: &SpellCohortFixture{Profile: PaladinCastProfile, Entitled: true, Spells: []string{CureWoundsSpell}}}
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected the Paladin's entitlement", class)
		}
	}
	// A level 5 Paladin prepares 6 spells and a level 1 Paladin 2.
	for level, want := range map[int]int{1: 2, 2: 3, 5: 6, 9: 9, 17: 14, 20: 15} {
		if PaladinPreparedCount(level) != want {
			t.Errorf("level %d prepares %d, want %d", level, PaladinPreparedCount(level), want)
		}
	}
	if PaladinPreparedCount(0) != 0 || PaladinPreparedCount(21) != 0 {
		t.Error("prepared count out of range")
	}
}

// A Holy Symbol is the Paladin's Spellcasting Focus: it replaces only a
// Material component with no price that is not consumed.
func TestPaladinHolySymbolSubstitutesOnlyForUnpricedMaterials(t *testing.T) {
	for _, tc := range []struct {
		spell string
		ok    bool
	}{{DetectPoisonSpell, true}, {AidSpell, true}, {GentleReposeSpell, false}, {WardingBondSpell, false}, {RevivifySpell, false}} {
		spell, _ := CohortSpellByID(tc.spell)
		reason := ResolveCastComponents(spell.ComponentNeed(), ComponentAccess{Source: CastFromClass, Voice: true, FreeHand: true, Focus: true})
		if (reason == "") != tc.ok {
			t.Errorf("%s with a Holy Symbol and no material: %q", tc.spell, reason)
		}
	}
	// Without a free hand, the Somatic component fails; without a voice, the Verbal one.
	for name, edit := range map[string]func(*CastingBuild){"no hand": func(c *CastingBuild) { c.Somatic = false }, "no voice": func(c *CastingBuild) { c.Verbal = false }} {
		h := paladinCaster(paladinBuild(t, 9, 16), AidSpell)
		edit(h.build.Casting)
		b := h.fresh()
		if _, err := BeginCohortCast(&b, h.sheet(), AidSpell, 2, "cast", 10); err == nil {
			t.Errorf("%s: cast", name)
		}
	}
	// No focus: a no-cost Material component is missing.
	h := paladinCaster(paladinBuild(t, 9, 16), DetectPoisonSpell)
	h.build.Casting.Focus = false
	b := h.fresh()
	if _, err := BeginCohortCast(&b, h.sheet(), DetectPoisonSpell, 1, "cast", 10); err == nil {
		t.Error("Detect Poison and Disease without a focus")
	}
}

// Spell attacks and saves read the Paladin's own Charisma, never Wisdom.
func TestPaladinSpellAttackUsesCharisma(t *testing.T) {
	g := paladinCaster(paladinBuild(t, 2, 16), CureWoundsSpell)
	sheet := g.sheet()
	if sheet.Spellcasting.Modifier.Value != 3 || sheet.Proficiency.Value != 2 {
		t.Fatalf("%+v", sheet.Spellcasting)
	}
}
