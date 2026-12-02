package srd521

import (
	"slices"
	"testing"
)

// druidCaster gives a class feature Druid the cast entitlement with every
// component available.
func druidCaster(g *featureBuild, spells ...string) *featureBuild {
	g.build.Casting = &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: DruidCastProfile, Entitled: true, Spells: spells}}
	g.build.Abilities["wisdom"] = 16
	return g
}

func TestDruidSpellListIsThePrintedList(t *testing.T) {
	list := DruidSpellList()
	if len(list) != 124 {
		t.Fatalf("%d entries", len(list))
	}
	var counts [10]int
	for _, s := range list {
		counts[s.Level]++
	}
	if counts != DruidSpellCounts {
		t.Fatalf("per level %v", counts)
	}
	// The Druid has Elementalism and Starry Wisp but not Sacred Flame.
	for id, want := range map[string]bool{"produce-flame": true, "cure-wounds": true, "goodberry": true, "sacred-flame": false, "magic-missile": false, "fireball": false} {
		if _, got := DruidListSpell(id); got != want {
			t.Errorf("%s on the list: %t", id, got)
		}
	}
	if DruidCantrips(1) != 2 || DruidCantrips(4) != 3 || DruidCantrips(10) != 4 || DruidPreparedCount(1) != 4 || DruidPreparedCount(5) != 9 || DruidPreparedCount(20) != 22 || DruidPreparedCount(21) != 0 {
		t.Fatal("table columns")
	}
}

// #637: a Druid casts with Wisdom from the full caster slots. Wisdom 16 at
// Proficiency Bonus +3 gives save DC 14 and spell attack +6.
func TestDruidCastsWithWisdomFromItsOwnSlots(t *testing.T) {
	g := druidCaster(resourceBuild(t, "druid", 5, 20), CureWoundsSpell, DetectMagicID, PoisonSpraySpell)
	sheet := g.sheet()
	if !IsSpellCohortFixture(sheet) || sheet.Spellcasting.Ability != "wisdom" || sheet.Spellcasting.Modifier.Value != 3 {
		t.Fatalf("spellcasting: %+v", sheet.Spellcasting)
	}
	if !HasFeature(sheet, FeatureDruidSpellcasting) {
		t.Fatal("Spellcasting is not playable")
	}
	if dc, attack := 8+sheet.Proficiency.Value+sheet.Spellcasting.Modifier.Value, sheet.Proficiency.Value+sheet.Spellcasting.Modifier.Value; dc != 14 || attack != 6 {
		t.Fatalf("DC %d attack %d", dc, attack)
	}
	if s := spellNamed(sheet, CureWoundsSpell); s == nil || !s.Prepared || !slices.Equal(s.SlotLevels, []int{1, 2, 3}) || !s.ComponentsAvailable {
		t.Fatalf("Cure Wounds entry: %+v", s)
	}
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, CureWoundsSpell, 1, "cast-1", 100)
	if err != nil || r.SlotLevel != 1 || r.SlotsBefore != 9 || r.SlotsAfter != 8 || !slices.Equal(b.Features.SlotsSpent, []int{1}) {
		t.Fatalf("Cure Wounds: %+v %v %v", r, err, b.Features.SlotsSpent)
	}
	// An upcast spends the higher slot only.
	b = g.fresh()
	if _, err = BeginCohortCast(&b, sheet, CureWoundsSpell, 3, "cast-2", 100); err != nil || !slices.Equal(b.Features.SlotsSpent, []int{0, 0, 1}) {
		t.Fatalf("upcast: %v %v", err, b.Features.SlotsSpent)
	}
	// A cantrip spends no slot; a prepared Ritual casts as a Ritual, no slot,
	// 10 minutes longer.
	b = g.fresh()
	if r, err = BeginCohortCast(&b, sheet, PoisonSpraySpell, 0, "cast-3", 100); err != nil || r.SlotLevel != 0 || b.Features.SlotsSpent != nil {
		t.Fatalf("cantrip: %+v %v", r, err)
	}
	if r, err = BeginCohortCast(&b, sheet, DetectMagicID+":"+CohortRitual, 0, "cast-4", 100); err != nil || r.SlotLevel != 0 || r.TimeAfter != 706 {
		t.Fatalf("ritual: %+v %v", r, err)
	}
	// The other mental scores don't cast: Charisma 20 changed nothing above,
	// and Intelligence 20 doesn't either.
	g.build.Abilities["intelligence"] = 20
	if got := g.sheet().Spellcasting; got.Ability != "wisdom" || got.Modifier.Value != 3 {
		t.Fatalf("Intelligence adapter: %+v", got)
	}
	for _, c := range []struct {
		name, entry string
		slot        int
	}{
		{"unprepared", ThunderwaveSpell, 1},
		{"no slot of that level", CureWoundsSpell, 6},
		{"below its level", AidSpell, 1},
		{"no Ritual tag", CureWoundsSpell + ":" + CohortRitual, 0},
		{"a Ritual upcast", DetectMagicID + ":" + CohortRitual, 1},
		{"Mastery is Wizard only", CureWoundsSpell + ":" + CohortMastery, 1},
		{"Signature is Wizard only", CureWoundsSpell + ":" + CohortSignature, 3},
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

func TestDruidCastEntitlementNegatives(t *testing.T) {
	for name, tc := range map[string]struct {
		level  int
		spells []string
		edit   func(*featureBuild)
	}{
		"not on the Druid list":      {5, []string{SacredFlameSpell}, nil},
		"a Paladin-only spell":       {5, []string{DivineFavorSpell}, nil},
		"a repeat":                   {5, []string{CureWoundsSpell, CureWoundsSpell}, nil},
		"above its slots":            {1, []string{AidSpell}, nil},
		"too many cantrips":          {1, []string{GuidanceSpell, ProduceFlameSpell, ShillelaghSpell}, nil},
		"too many prepared":          {1, []string{CureWoundsSpell, DetectMagicID, ThunderwaveSpell, GoodberrySpell, EntangleSpell}, nil},
		"not a cohort spell":         {5, []string{"command-everything"}, nil},
		"the Cleric profile":         {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Profile = SpellCohortProfile }},
		"the Paladin profile":        {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Profile = PaladinCastProfile }},
		"not entitled":               {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Entitled = false }},
		"a saved cohort slot":        {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Slots[0] = 1 }},
		"a Warding Bond":             {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Bond = &WardingBondLink{} }},
		"another casting field":      {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.Prepared = true }},
		"a Fighter with the Druid's": {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Class = "fighter" }},
	} {
		g := druidCaster(resourceBuild(t, "druid", tc.level, 10), tc.spells...)
		if tc.edit != nil {
			tc.edit(g)
		}
		if _, err := g.project(); err == nil {
			t.Errorf("%s: projected", name)
		}
	}
	// Other classes of the class feature fixture cast nothing from it.
	for _, class := range []string{"fighter", "bard", "ranger"} {
		g := resourceBuild(t, class, 5, 16)
		g.build.Casting = &CastingBuild{SpellCohort: &SpellCohortFixture{Profile: DruidCastProfile, Entitled: true, Spells: []string{CureWoundsSpell}}}
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected the Druid's entitlement", class)
		}
	}
	// Without the entitlement a Druid casts nothing.
	if sheet := resourceBuild(t, "druid", 5, 10).sheet(); sheet.Spellcasting != nil || HasFeature(sheet, FeatureDruidSpellcasting) {
		t.Fatalf("an unentitled Druid casts: %+v", sheet.Spellcasting)
	}
}

// A Druidic Focus is the Druid's Spellcasting Focus: it replaces only a
// Material component with no price that the spell doesn't consume.
func TestDruidicFocusSubstitutesOnlyForUnpricedMaterials(t *testing.T) {
	for _, tc := range []struct {
		spell string
		ok    bool
	}{{DetectPoisonSpell, true}, {GoodberrySpell, true}, {GreaterRestoration, false}, {StoneskinSpell, false}} {
		spell, _ := CohortSpellByID(tc.spell)
		reason := ResolveCastComponents(spell.ComponentNeed(), ComponentAccess{Source: CastFromClass, Voice: true, FreeHand: true, Focus: true})
		if (reason == "") != tc.ok {
			t.Errorf("%s with a Druidic Focus and no material: %q", tc.spell, reason)
		}
	}
	for name, edit := range map[string]func(*CastingBuild){"no hand": func(c *CastingBuild) { c.Somatic = false }, "no voice": func(c *CastingBuild) { c.Verbal = false }, "no focus": func(c *CastingBuild) { c.Focus = false }} {
		h := druidCaster(resourceBuild(t, "druid", 5, 10), DetectPoisonSpell)
		edit(h.build.Casting)
		b := h.fresh()
		if _, err := BeginCohortCast(&b, h.sheet(), DetectPoisonSpell, 1, "cast", 10); err == nil {
			t.Errorf("%s: cast", name)
		}
	}
}

// The land's spells are always prepared, outside the prepared count, and are
// Druid spells; a different land or a lower level gives other spells.
func TestCircleLandSpellsCastOutsideThePreparedCount(t *testing.T) {
	arid := func(level int, spells ...string) *featureBuild {
		g := druidCaster(circleBuild(t, level, "arid"), spells...)
		return g
	}
	g := arid(5)
	sheet := g.sheet()
	for _, id := range []string{BlurSpell, BurningHandsSpell, FireBoltSpell, FireballSpell} {
		s := spellNamed(sheet, id)
		if s == nil || !s.Prepared || !s.Playable {
			t.Errorf("%s: %+v", id, s)
		}
	}
	// Burning Hands is a level 1 spell cast through a slot; Fire Bolt is a
	// cantrip that is not on the printed Druid list.
	if _, onList := DruidListSpell(FireBoltSpell); onList {
		t.Fatal("Fire Bolt is on the Druid list")
	}
	b := g.fresh()
	if r, err := BeginCohortCast(&b, sheet, BurningHandsSpell, 1, "cast-1", 100); err != nil || r.SlotLevel != 1 {
		t.Fatalf("Burning Hands: %+v %v", r, err)
	}
	if _, err := BeginCohortCast(&b, sheet, FireBoltSpell, 0, "cast-2", 100); err != nil {
		t.Fatalf("Fire Bolt: %v", err)
	}
	// Wall of Stone waits for level 9, and another land's spells aren't held.
	if CohortEntitledAt(&b, 5, "wall-of-stone") || CohortEntitledAt(&b, 5, FogCloudSpell) || CohortEntitledAt(&b, 4, FireballSpell) || !CohortEntitledAt(&b, 5, FireballSpell) {
		t.Fatal("land spells by level or land")
	}
	// A full cantrip list (three at level 5) and a full prepared list (nine)
	// still fit beside the land's spells: the land adds to neither count, and
	// a tenth prepared spell doesn't fit.
	nine := []string{CureWoundsSpell, DetectMagicID, EntangleSpell, GoodberrySpell, AidSpell, BarkskinSpell, PassWithoutTrace, LocateObjectSpell, SpikeGrowthSpell}
	three := []string{GuidanceSpell, ProduceFlameSpell, PoisonSpraySpell}
	if _, err := arid(5, slices.Concat(three, nine)...).project(); err != nil {
		t.Fatalf("full lists beside a land: %v", err)
	}
	if _, err := arid(5, slices.Concat(three, nine, []string{DarkvisionSpell})...).project(); err == nil {
		t.Fatal("ten prepared spells projected")
	}
	// A Druid that isn't of the Circle of the Land, or has no land, has none.
	none := druidCaster(resourceBuild(t, "druid", 5, 10), CureWoundsSpell)
	if CohortEntitledAt(&none.build, 5, FireballSpell) {
		t.Fatal("Fireball without a land")
	}
	// Casting needs the land spell's own slot: Fireball at 3.
	if _, err := BeginCohortCast(&b, sheet, FireballSpell, 3, "cast-3", 100); err != nil {
		t.Fatalf("Fireball: %v", err)
	}
	// A listed spell that is also on the land isn't counted twice.
	dup := arid(5, BurningHandsSpell)
	if _, err := dup.project(); err != nil {
		t.Fatalf("duplicate of a land spell: %v", err)
	}
}

// #660: a level 18 Druid casts in a Wild Shape form, except a spell whose
// Material component has a cost or is consumed.
func TestBeastSpellsCastInWildShapeExceptCostlyOrConsumedMaterials(t *testing.T) {
	for level := 2; level < BeastSpellsLevel; level++ {
		if BeastSpellsReason(level, CureWoundsSpell) == "" {
			t.Errorf("level %d casts in a form", level)
		}
	}
	for _, c := range []struct {
		entry string
		ok    bool
	}{
		{CureWoundsSpell, true},
		{GuidanceSpell, true},
		{DetectPoisonSpell, true},
		{DetectMagicID + ":" + CohortRitual, true},
		{GreaterRestoration, false},
		{StoneskinSpell, false},
		{NondetectionSpell, false},
		{ChromaticOrbSpell, false},
		{"not-a-spell", false},
	} {
		if got := BeastSpellsReason(BeastSpellsLevel, c.entry); (got == "") != c.ok {
			t.Errorf("%s at level 18: %q", c.entry, got)
		}
	}
	if BeastSpellsReason(20, CureWoundsSpell) != "" {
		t.Error("level 20")
	}
	// The feature row appears at level 18 and not before.
	for level, want := range map[int]bool{17: false, 18: true, 20: true} {
		if got := HasFeature(resourceBuild(t, "druid", level, 10).sheet(), FeatureBeastSpells); got != want {
			t.Errorf("level %d Beast Spells row: %t", level, got)
		}
	}
	if note := WildShapeCastingNote(17); note != "You can't cast spells." {
		t.Errorf("level 17 note: %q", note)
	}
}

// #671: a level 6 Circle Druid casts one prepared Circle spell of level 1 or
// higher with no slot, once until a Long Rest, at the spell's own level.
func TestNaturalRecoveryCastsOneCircleSpellWithoutASlot(t *testing.T) {
	g := druidCaster(circleBuild(t, 6, "arid"), CureWoundsSpell)
	sheet := g.sheet()
	if s := spellNamed(sheet, BurningHandsSpell); s == nil || !slices.ContainsFunc(s.Choices, func(c SpellChoice) bool { return c.ID == CohortNatural }) {
		t.Fatalf("Burning Hands choices: %+v", s)
	}
	if s := spellNamed(sheet, FireBoltSpell); slices.ContainsFunc(s.Choices, func(c SpellChoice) bool { return c.ID == CohortNatural }) {
		t.Fatal("a cantrip offers Natural Recovery")
	}
	if s := spellNamed(sheet, CureWoundsSpell); slices.ContainsFunc(s.Choices, func(c SpellChoice) bool { return c.ID == CohortNatural }) {
		t.Fatal("a spell the Druid prepared itself offers Natural Recovery")
	}
	if got := resourceMap(sheet)[ResourceNaturalRecovery]; got != "1/1" {
		t.Fatalf("resource %q", got)
	}
	natural := BurningHandsSpell + ":" + CohortNatural
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, natural, 1, "cast-1", 100)
	if err != nil || r.SlotLevel != 1 || r.SlotsAfter != r.SlotsBefore || b.Features.SlotsSpent != nil || b.Features.NaturalRecoverySpent != 1 {
		t.Fatalf("free cast: %+v %v %+v", r, err, b.Features)
	}
	// The use is spent until a Long Rest; the slots stay for ordinary casts.
	g.build.Features.NaturalRecoverySpent = 1
	if _, err := BeginCohortCast(&b, g.sheet(), natural, 1, "cast-2", 100); err == nil {
		t.Error("a second free cast")
	}
	if got := resourceMap(g.sheet())[ResourceNaturalRecovery]; got != "0/1" {
		t.Fatalf("spent resource %q", got)
	}
	g.build.Features.NaturalRecoverySpent = 0
	for name, c := range map[string]struct {
		entry string
		slot  int
	}{
		"an upcast":         {natural, 2},
		"a cantrip":         {FireBoltSpell + ":" + CohortNatural, 0},
		"a spell not held":  {FogCloudSpell + ":" + CohortNatural, 1},
		"a Druid's own":     {CureWoundsSpell + ":" + CohortNatural, 1},
		"a level 9 spell":   {"wall-of-stone:" + CohortNatural, 5},
		"the Mastery name":  {BurningHandsSpell + ":" + CohortMastery, 1},
		"no slot of a kind": {FireballSpell + ":" + CohortNatural, 2},
	} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, g.sheet(), c.entry, c.slot, "cast-x", 100); err == nil {
			t.Errorf("%s cast", name)
		}
	}
	// Level 5, another subclass and no land have no Natural Recovery.
	low := druidCaster(circleBuild(t, 5, "arid"), CureWoundsSpell)
	b = low.fresh()
	if _, err := BeginCohortCast(&b, low.sheet(), natural, 1, "cast-5", 100); err == nil {
		t.Error("level 5 cast")
	}
	if got := resourceMap(low.sheet())[ResourceNaturalRecovery]; got != "" {
		t.Errorf("level 5 resource %q", got)
	}
	plain := druidCaster(resourceBuild(t, "druid", 6, 10), CureWoundsSpell)
	b = plain.fresh()
	if _, err := BeginCohortCast(&b, plain.sheet(), CureWoundsSpell+":"+CohortNatural, 1, "cast-6", 100); err == nil {
		t.Error("a Druid with no circle cast")
	}
	// A Long Rest restores it; a Short Rest does not.
	g.build.Features.NaturalRecoverySpent = 1
	short := g.fresh()
	RecoverClassResources(&short, g.sheet(), &RechargeEvent{Event: RestCompleted})
	if short.Features.NaturalRecoverySpent != 1 {
		t.Fatal("a Short Rest restored the free cast")
	}
	long := g.fresh()
	RecoverClassResources(&long, g.sheet(), &RechargeEvent{Event: LongRestCompleted})
	if long.Features.NaturalRecoverySpent != 0 {
		t.Fatal("a Long Rest did not restore the free cast")
	}
}

func TestNaturesWardIsImmunityToPoisonedAndLandResistance(t *testing.T) {
	for land, want := range map[string]string{"arid": "fire", "polar": "cold", "temperate": "lightning", "tropical": "poison"} {
		sheet := circleBuild(t, 10, land).sheet()
		if !HasFeature(sheet, FeatureNaturesWard) || len(sheet.Resistances) != 1 || sheet.Resistances[0].DamageType != want || NaturesWardResistance(land) != want {
			t.Errorf("%s: %+v", land, sheet.Resistances)
		}
		if got := circleBuild(t, 9, land).sheet(); HasFeature(got, FeatureNaturesWard) || len(got.Resistances) != 0 {
			t.Errorf("%s at level 9: %+v", land, got.Resistances)
		}
	}
	// Without a land there is the immunity and no Resistance; another subclass
	// and no subclass have neither.
	none := circleBuild(t, 10, "").sheet()
	if !HasFeature(none, FeatureNaturesWard) || len(none.Resistances) != 0 {
		t.Fatalf("no land: %+v", none.Resistances)
	}
	if plain := resourceBuild(t, "druid", 10, 10).sheet(); HasFeature(plain, FeatureNaturesWard) || len(plain.Resistances) != 0 {
		t.Fatalf("no subclass: %+v", plain.Resistances)
	}
	if NaturesWardResistance("swamp") != "" {
		t.Error("an unknown land resists")
	}
}
