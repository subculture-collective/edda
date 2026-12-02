package srd521

import (
	"slices"
	"strings"
	"testing"
)

// clericCaster gives a class feature Cleric the cast entitlement with every
// component available (the Holy Symbol is the focus).
func clericCaster(g *featureBuild, spells ...string) *featureBuild {
	g.build.Casting = &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: ClericCastProfile, Entitled: true, Spells: spells}}
	g.build.Abilities["wisdom"] = 16
	return g
}

// lifeCleric is a Life Domain Cleric of level with the cast entitlement.
func lifeCleric(t *testing.T, level int, spells ...string) *featureBuild {
	t.Helper()
	g := clericCaster(resourceBuild(t, "cleric", level, 10), spells...)
	g.build.Features.Subclass = LifeDomain
	return g
}

// #503: the Cleric list is the printed one: 109 entries, with exact identity.
func TestClericSpellListIsThePrintedList(t *testing.T) {
	list := ClericSpellList()
	if len(list) != 109 {
		t.Fatalf("%d entries", len(list))
	}
	var counts [10]int
	for _, s := range list {
		counts[s.Level]++
	}
	if counts != ClericSpellCounts {
		t.Fatalf("per level %v", counts)
	}
	// Sacred Flame and Spirit Guardians are Cleric spells; Fireball, Magic
	// Missile and Produce Flame are not, and an alias or a source-version
	// prefix is never a member.
	for id, want := range map[string]bool{"sacred-flame": true, "spirit-guardians": true, "cure-wounds": true, "mass-heal": true, "fireball": false, "magic-missile": false, "produce-flame": false, "srd-5.2.1:content/spells/cure-wounds": false, "Cure Wounds": false, "": false} {
		if _, got := ClericListSpell(id); got != want {
			t.Errorf("%q on the list: %t", id, got)
		}
	}
	if ClericCantrips(1) != 3 || ClericCantrips(3) != 3 || ClericCantrips(4) != 4 || ClericCantrips(9) != 4 || ClericCantrips(10) != 5 || ClericPreparedCount(1) != 4 || ClericPreparedCount(5) != 9 || ClericPreparedCount(20) != 22 || ClericPreparedCount(21) != 0 {
		t.Fatal("table columns")
	}
	// Selection metadata is not executable availability: a listed spell with
	// no cohort effect can't be prepared.
	if _, cohort := CohortSpellByID("spirit-guardians"); cohort {
		t.Skip("Spirit Guardians is a cohort spell now")
	}
	g := clericCaster(resourceBuild(t, "cleric", 5, 10), "spirit-guardians")
	if _, err := g.project(); err == nil {
		t.Fatal("a listed spell without an effect projected")
	}
}

// #556: a Cleric casts with Wisdom from the full caster slots. Wisdom 16 at
// Proficiency Bonus +3 gives save DC 14 and spell attack +6.
func TestClericCastsWithWisdomFromItsOwnSlots(t *testing.T) {
	g := clericCaster(resourceBuild(t, "cleric", 5, 20), CureWoundsSpell, DetectMagicID, SacredFlameSpell)
	sheet := g.sheet()
	if !IsSpellCohortFixture(sheet) || sheet.Spellcasting.Ability != "wisdom" || sheet.Spellcasting.Modifier.Value != 3 || CohortClass(sheet) != "" {
		t.Fatalf("spellcasting: %+v", sheet.Spellcasting)
	}
	if !HasFeature(sheet, FeatureClericSpellcasting) {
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
	// An upcast spends the higher slot only; a cantrip spends none; a
	// prepared Ritual casts as a Ritual, no slot, 10 minutes longer.
	b = g.fresh()
	if _, err = BeginCohortCast(&b, sheet, CureWoundsSpell, 3, "cast-2", 100); err != nil || !slices.Equal(b.Features.SlotsSpent, []int{0, 0, 1}) {
		t.Fatalf("upcast: %v %v", err, b.Features.SlotsSpent)
	}
	b = g.fresh()
	if r, err = BeginCohortCast(&b, sheet, SacredFlameSpell, 0, "cast-3", 100); err != nil || r.SlotLevel != 0 || b.Features.SlotsSpent != nil {
		t.Fatalf("cantrip: %+v %v", r, err)
	}
	if r, err = BeginCohortCast(&b, sheet, DetectMagicID+":"+CohortRitual, 0, "cast-4", 100); err != nil || r.SlotLevel != 0 || r.TimeAfter != 706 {
		t.Fatalf("ritual: %+v %v", r, err)
	}
	// Intelligence and Charisma don't cast.
	g.build.Abilities["intelligence"], g.build.Abilities["charisma"] = 20, 20
	if got := g.sheet().Spellcasting; got.Ability != "wisdom" || got.Modifier.Value != 3 {
		t.Fatalf("other ability: %+v", got)
	}
	for _, c := range []struct {
		name, entry string
		slot        int
	}{
		{"unprepared", HoldPersonSpell, 2},
		{"no slot of that level", CureWoundsSpell, 6},
		{"below its level", AidSpell, 1},
		{"no Ritual tag", CureWoundsSpell + ":" + CohortRitual, 0},
		{"a Ritual upcast", DetectMagicID + ":" + CohortRitual, 1},
		{"Mastery is Wizard only", CureWoundsSpell + ":" + CohortMastery, 1},
		{"Signature is Wizard only", CureWoundsSpell + ":" + CohortSignature, 3},
		{"Natural Recovery is the Druid's", CureWoundsSpell + ":" + CohortNatural, 1},
		{"Divine Intervention needs level 10", CureWoundsSpell + ":" + CohortIntervention, 1},
	} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, c.entry, c.slot, "cast-x", 100); err == nil {
			t.Errorf("%s: %s at %d cast", c.name, c.entry, c.slot)
		}
	}
	g.build.Features.SlotsSpent = []int{4}
	b = g.fresh()
	if _, err := BeginCohortCast(&b, g.sheet(), CureWoundsSpell, 1, "cast-y", 100); err == nil {
		t.Error("cast without a slot")
	}
}

func TestClericCastEntitlementNegatives(t *testing.T) {
	for name, tc := range map[string]struct {
		level  int
		spells []string
		edit   func(*featureBuild)
	}{
		"not on the Cleric list":      {5, []string{FireballSpell}, nil},
		"a Paladin-only spell":        {5, []string{DivineFavorSpell}, nil},
		"a repeat":                    {5, []string{CureWoundsSpell, CureWoundsSpell}, nil},
		"above its slots":             {1, []string{AidSpell}, nil},
		"too many cantrips":           {1, []string{GuidanceSpell, SacredFlameSpell, ResistanceSpell, ThaumaturgySpell}, nil},
		"too many prepared":           {1, []string{CureWoundsSpell, DetectMagicID, CommandSpell, DetectEvilGoodSpell, ProtectionFromEvilAndGoodSpell}, nil},
		"not a cohort spell":          {5, []string{"command-everything"}, nil},
		"the cohort Cleric profile":   {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Profile = SpellCohortProfile }},
		"the Druid profile":           {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Profile = DruidCastProfile }},
		"not entitled":                {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Entitled = false }},
		"a saved cohort slot":         {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Slots[0] = 1 }},
		"a Warding Bond":              {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Bond = &WardingBondLink{} }},
		"another casting field":       {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.Prepared = true }},
		"a Fighter with the Cleric's": {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Class = "fighter" }},
	} {
		g := clericCaster(resourceBuild(t, "cleric", tc.level, 10), tc.spells...)
		if tc.edit != nil {
			tc.edit(g)
		}
		if _, err := g.project(); err == nil {
			t.Errorf("%s: projected", name)
		}
	}
	for _, class := range []string{"fighter", "bard", "druid"} {
		g := resourceBuild(t, class, 5, 16)
		g.build.Casting = &CastingBuild{SpellCohort: &SpellCohortFixture{Profile: ClericCastProfile, Entitled: true, Spells: []string{CureWoundsSpell}}}
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected the Cleric's entitlement", class)
		}
	}
	if sheet := resourceBuild(t, "cleric", 5, 10).sheet(); sheet.Spellcasting != nil || HasFeature(sheet, FeatureClericSpellcasting) {
		t.Fatalf("an unentitled Cleric casts: %+v", sheet.Spellcasting)
	}
}

// A Holy Symbol is the Cleric's Spellcasting Focus: it replaces only a
// Material component with no price that the spell doesn't consume.
func TestHolySymbolSubstitutesOnlyForUnpricedMaterials(t *testing.T) {
	for _, tc := range []struct {
		spell string
		ok    bool
	}{{DetectPoisonSpell, true}, {AidSpell, true}, {GreaterRestoration, false}, {RevivifySpell, false}} {
		spell, _ := CohortSpellByID(tc.spell)
		reason := ResolveCastComponents(spell.ComponentNeed(), ComponentAccess{Source: CastFromClass, Voice: true, FreeHand: true, Focus: true})
		if (reason == "") != tc.ok {
			t.Errorf("%s with a Holy Symbol and no material: %q", tc.spell, reason)
		}
	}
	for name, edit := range map[string]func(*CastingBuild){"no hand": func(c *CastingBuild) { c.Somatic = false }, "no voice": func(c *CastingBuild) { c.Verbal = false }, "no focus": func(c *CastingBuild) { c.Focus = false }} {
		h := clericCaster(resourceBuild(t, "cleric", 5, 10), DetectPoisonSpell)
		edit(h.build.Casting)
		b := h.fresh()
		if _, err := BeginCohortCast(&b, h.sheet(), DetectPoisonSpell, 1, "cast", 10); err == nil {
			t.Errorf("%s: cast", name)
		}
	}
}

// #557, #578 mechanism: the Life Domain's spells are always prepared from
// level 3, outside the prepared count, and are Cleric spells.
func TestLifeDomainSpellsAreAlwaysPreparedOutsideTheCount(t *testing.T) {
	want := map[int][]string{
		2: nil,
		3: {"aid", "bless", "cure-wounds", "lesser-restoration"},
		5: {"aid", "bless", "cure-wounds", "lesser-restoration", "mass-healing-word", "revivify"},
		7: {"aid", "bless", "cure-wounds", "lesser-restoration", "mass-healing-word", "revivify", "aura-of-life", "death-ward"},
		9: {"aid", "bless", "cure-wounds", "lesser-restoration", "mass-healing-word", "revivify", "aura-of-life", "death-ward", "greater-restoration", "mass-cure-wounds"},
	}
	for level, spells := range want {
		if got := LifeDomainSpells(level); !slices.Equal(got, spells) {
			t.Errorf("level %d: %v", level, got)
		}
	}
	// A level 5 Life Cleric with no spells of its own already casts Cure
	// Wounds, Aid and Revivify; the 9th level spells wait for level 9.
	g := lifeCleric(t, 5)
	sheet := g.sheet()
	for _, id := range []string{CureWoundsSpell, AidSpell, MassHealingWord, RevivifySpell} {
		if s := spellNamed(sheet, id); s == nil || !s.Prepared || !s.Playable {
			t.Errorf("%s: %+v", id, s)
		}
	}
	b := g.fresh()
	if r, err := BeginCohortCast(&b, sheet, AidSpell, 2, "cast-1", 100); err != nil || r.SlotLevel != 2 {
		t.Fatalf("Aid: %+v %v", r, err)
	}
	if CohortEntitledAt(&b, 5, MassCureWoundsSpell) || CohortEntitledAt(&b, 4, MassHealingWord) || !CohortEntitledAt(&b, 5, MassHealingWord) {
		t.Fatal("domain spells by level")
	}
	// The domain adds to neither count: nine leveled and four cantrips fit
	// beside it at level 5, a tenth leveled spell doesn't.
	nine := []string{CommandSpell, DetectMagicID, DetectEvilGoodSpell, DetectPoisonSpell, ProtectionFromEvilAndGoodSpell, PurifyFoodAndDrinkSpell, BlindnessDeafnessSpell, ContinualFlameSpell, EnhanceAbilitySpell}
	four := []string{GuidanceSpell, SacredFlameSpell, ResistanceSpell, ThaumaturgySpell}
	if _, err := lifeCleric(t, 5, slices.Concat(four, nine)...).project(); err != nil {
		t.Fatalf("full lists beside the domain: %v", err)
	}
	if _, err := lifeCleric(t, 5, slices.Concat(four, nine, []string{HoldPersonSpell})...).project(); err == nil {
		t.Fatal("ten prepared spells projected")
	}
	// A domain spell that is also listed is not counted twice.
	if _, err := lifeCleric(t, 5, slices.Concat(four, nine, []string{CureWoundsSpell})...).project(); err != nil {
		t.Fatalf("a duplicate of a domain spell: %v", err)
	}
	// Without the domain, or before level 3, nothing is added.
	none := clericCaster(resourceBuild(t, "cleric", 5, 10))
	if CohortEntitledAt(&none.build, 5, CureWoundsSpell) {
		t.Fatal("Cure Wounds without the domain")
	}
	if CohortEntitledAt(&lifeCleric(t, 2).build, 2, CureWoundsSpell) {
		t.Fatal("a domain spell at level 2")
	}
}

// #579, #581, #582: the Life Domain's healing features.
func TestLifeDomainHealingFeatures(t *testing.T) {
	disciple := lifeCleric(t, 3).sheet()
	blessed := lifeCleric(t, 6).sheet()
	supreme := lifeCleric(t, 17).sheet()
	plain := clericCaster(resourceBuild(t, "cleric", 6, 10), CureWoundsSpell).sheet()
	// Disciple of Life: 2 plus the slot level, only with a slot.
	for slot, want := range map[int]int{0: 0, 1: 3, 2: 4, 5: 7, 9: 11} {
		if got := DiscipleOfLifeBonus(disciple, slot); got != want {
			t.Errorf("Disciple of Life at slot %d: %d", slot, got)
		}
	}
	if DiscipleOfLifeBonus(plain, 1) != 0 || DiscipleOfLifeBonus(resourceBuild(t, "cleric", 6, 10).sheet(), 1) != 0 {
		t.Error("Disciple of Life without the domain or casting")
	}
	// Blessed Healer: level 6, once, only when another creature was healed.
	for _, c := range []struct {
		slot, others, want int
	}{{1, 1, 3}, {2, 4, 4}, {3, 0, 0}, {0, 2, 0}} {
		if got := BlessedHealerBonus(blessed, c.slot, c.others); got != c.want {
			t.Errorf("Blessed Healer slot %d others %d: %d", c.slot, c.others, got)
		}
	}
	if BlessedHealerBonus(disciple, 1, 1) != 0 || BlessedHealerBonus(plain, 1, 1) != 0 {
		t.Error("Blessed Healer before level 6 or without the domain")
	}
	// Supreme Healing: every healing die is its largest face; before 17 the
	// dice are the caller's.
	rolled := &clericFaceDice{values: []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 0}}
	rolls, total, err := MassCureWoundsRoll(5, 3, HealingDice(supreme, rolled))
	if err != nil || !slices.Equal(rolls, []int{8, 8, 8, 8, 8}) || total != 43 {
		t.Fatalf("maximized Mass Cure Wounds: %v %d %v", rolls, total, err)
	}
	rolls, total, err = CureWoundsRoll(2, 3, HealingDice(blessed, rolled))
	if err != nil || !slices.Equal(rolls, []int{1, 1, 1, 1}) || total != 7 {
		t.Fatalf("unmaximized Cure Wounds: %v %d %v", rolls, total, err)
	}
	if _, ok := HealingDice(supreme, rolled).(maximizedDice); !ok {
		t.Fatal("not maximized at 17")
	}
	if _, ok := HealingDice(lifeCleric(t, 16).sheet(), rolled).(maximizedDice); ok {
		t.Fatal("maximized at 16")
	}
}

// clericFaceDice returns the faces it was given, then 0.
type clericFaceDice struct{ values []int }

func (d *clericFaceDice) Intn(n int) int {
	if len(d.values) == 0 {
		return 0
	}
	v := d.values[0]
	d.values = d.values[1:]
	return min(v, n-1)
}

// #574: Divine Intervention casts one Cleric spell of level 1 to 5 with no slot
// or Material component, once until a Long Rest.
func TestDivineInterventionCastsOneUnpreparedSpellWithNoSlot(t *testing.T) {
	g := clericCaster(resourceBuild(t, "cleric", 10, 10), CureWoundsSpell)
	sheet := g.sheet()
	if !slices.Contains(ids(sheet.Capabilities), FeatureDivineIntervention) || resourceMap(sheet)[ResourceDivineIntervention] != "1/1" {
		t.Fatalf("row or use: %v %v", ids(sheet.Capabilities), resourceMap(sheet))
	}
	// Hold Person is on the list and unprepared; it casts at its own level.
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, HoldPersonSpell+":"+CohortIntervention, 2, "cast-1", 100)
	if err != nil || r.SlotLevel != 2 || r.SlotsAfter != r.SlotsBefore || b.Features.SlotsSpent != nil || b.Features.DivineInterventionSpent != 1 || r.Spell != HoldPersonSpell {
		t.Fatalf("Hold Person: %+v %v %+v", r, err, b.Features)
	}
	// The one use is gone until a Long Rest.
	g.build.Features.DivineInterventionSpent = 1
	b = g.fresh()
	if _, err := BeginCohortCast(&b, g.sheet(), HoldPersonSpell+":"+CohortIntervention, 2, "cast-2", 100); err == nil {
		t.Error("a second use")
	}
	g.build.Features.DivineInterventionSpent = 0
	for name, c := range map[string]struct {
		entry string
		slot  int
	}{
		"a higher slot":               {HoldPersonSpell + ":" + CohortIntervention, 3},
		"a level 6 spell":             {"sunbeam:" + CohortIntervention, 6},
		"a cantrip":                   {SacredFlameSpell + ":" + CohortIntervention, 0},
		"a spell off the list":        {FireballSpell + ":" + CohortIntervention, 3},
		"a costly Material component": {RevivifySpell + ":" + CohortIntervention, 3},
		"a consumed component":        {GreaterRestoration + ":" + CohortIntervention, 5},
		"a longer casting time":       {"animate-dead:" + CohortIntervention, 3},
		"a Ritual casting":            {DetectMagicID + ":" + CohortRitual + ":" + CohortIntervention, 0},
	} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, c.entry, c.slot, "cast-x", 100); err == nil {
			t.Errorf("%s: cast", name)
		}
	}
	// A spell with an option of its own can't take the one choice.
	b = g.fresh()
	if _, err := BeginCohortCast(&b, sheet, LesserRestoration+":"+CohortIntervention, 2, "cast-3", 100); err == nil {
		t.Error("Lesser Restoration without its condition")
	}
	// Mass Healing Word is a Bonus Action spell of level 3, and eligible.
	b = g.fresh()
	if r, err := BeginCohortCast(&b, sheet, MassHealingWord+":"+CohortIntervention, 3, "cast-3b", 100); err != nil || r.SlotLevel != 3 {
		t.Errorf("Mass Healing Word: %+v %v", r, err)
	}
	g.build.Casting.Verbal = false
	b = g.fresh()
	if _, err := BeginCohortCast(&b, g.sheet(), HoldPersonSpell+":"+CohortIntervention, 2, "cast-4", 100); err == nil {
		t.Error("cast without a voice")
	}
	// A level 9 Cleric has no Divine Intervention.
	nine := clericCaster(resourceBuild(t, "cleric", 9, 10), CureWoundsSpell)
	if slices.Contains(ids(nine.sheet().Capabilities), FeatureDivineIntervention) || resourceMap(nine.sheet())[ResourceDivineIntervention] != "" {
		t.Error("Divine Intervention at level 9")
	}
	b = nine.fresh()
	if _, err := BeginCohortCast(&b, nine.sheet(), HoldPersonSpell+":"+CohortIntervention, 2, "cast-5", 100); err == nil {
		t.Error("level 9 cast")
	}
}

// #575: the use comes back on a completed Long Rest and not on a Short Rest.
func TestDivineInterventionRecoversOnALongRestOnly(t *testing.T) {
	g := clericCaster(resourceBuild(t, "cleric", 10, 10), CureWoundsSpell)
	g.build.Features.DivineInterventionSpent = 1
	if got := resourceMap(g.sheet())[ResourceDivineIntervention]; got != "0/1" {
		t.Fatalf("spent: %s", got)
	}
	// A spent counter above the pool, or before level 10, is unreadable.
	g.build.Features.DivineInterventionSpent = 2
	if _, err := g.project(); err == nil {
		t.Error("two uses spent")
	}
	early := clericCaster(resourceBuild(t, "cleric", 9, 10), CureWoundsSpell)
	early.build.Features.DivineInterventionSpent = 1
	if _, err := early.project(); err == nil {
		t.Error("a use spent before level 10")
	}
}

// #571: Potent Spellcasting adds the Wisdom modifier to a Cleric cantrip's
// damage only; leveled spells, healing and other classes' cantrips get none.
func TestPotentSpellcastingAddsWisdomToClericCantripDamage(t *testing.T) {
	g := clericCaster(resourceBuild(t, "cleric", 7, 10), SacredFlameSpell, CureWoundsSpell)
	g.build.Features.BlessedStrikes = "potent-spellcasting"
	sheet := g.sheet()
	flame, _ := CohortSpellByID(SacredFlameSpell)
	if !HasFeature(sheet, FeatureClericPotent) || ClericPotentBonus(sheet, flame) != 3 {
		t.Fatalf("Sacred Flame: %d", ClericPotentBonus(sheet, flame))
	}
	for _, id := range []string{CureWoundsSpell, FireBoltSpell, GuidanceSpell, ProduceFlameSpell} {
		spell, _ := CohortSpellByID(id)
		if got := ClericPotentBonus(sheet, spell); id == GuidanceSpell && got != 3 || id != GuidanceSpell && got != 0 {
			t.Errorf("%s: %d", id, got)
		}
	}
	// Divine Strike, or no choice, gives none.
	g.build.Features.BlessedStrikes = BlessedStrikesDivine
	if HasFeature(g.sheet(), FeatureClericPotent) || ClericPotentBonus(g.sheet(), flame) != 0 {
		t.Error("Potent Spellcasting with Divine Strike")
	}
	g.build.Features.BlessedStrikes = ""
	if ClericPotentBonus(g.sheet(), flame) != 0 {
		t.Error("Potent Spellcasting with no choice")
	}
	// A negative modifier lowers the bonus.
	g.build.Features.BlessedStrikes = "potent-spellcasting"
	g.build.Abilities["wisdom"] = 8
	if got := ClericPotentBonus(g.sheet(), flame); got != -1 {
		t.Errorf("Wisdom 8: %d", got)
	}
}

// #573: Improved Blessed Strikes gives Temporary Hit Points of twice the
// Wisdom modifier, with no minimum, to a Cleric of level 14 with Potent
// Spellcasting, and its options are offered to no one else.
func TestImprovedPotentSpellcastingIsTwiceWisdomAtLevelFourteen(t *testing.T) {
	flame, _ := CohortSpellByID(SacredFlameSpell)
	cure, _ := CohortSpellByID(CureWoundsSpell)
	g := clericCaster(resourceBuild(t, "cleric", 14, 10), SacredFlameSpell, CureWoundsSpell)
	g.build.Features.BlessedStrikes = "potent-spellcasting"
	sheet := g.sheet()
	if !HasFeature(sheet, FeatureClericImprovedPotent) || ImprovedPotentTempHP(sheet, flame) != 6 || ImprovedPotentTempHP(sheet, cure) != 0 {
		t.Fatalf("level 14: %d", ImprovedPotentTempHP(sheet, flame))
	}
	choices := func(s *CharacterSheet) (out []string) {
		for _, spell := range s.Spellcasting.Spells {
			for _, c := range spell.Choices {
				if strings.HasPrefix(c.ID, "potent-") {
					out = append(out, spell.ID+":"+c.ID)
				}
			}
		}
		return out
	}
	if got := choices(sheet); !slices.Equal(got, []string{"sacred-flame:potent-self", "sacred-flame:potent-ally"}) {
		t.Errorf("choices: %v", got)
	}
	if _, _, ok := ParseCohortEntry("sacred-flame:potent-self"); !ok {
		t.Error("the entry does not parse")
	}
	if _, _, ok := ParseCohortEntry("cure-wounds:potent-self"); ok {
		t.Error("Cure Wounds takes the option")
	}
	// A negative or zero modifier gives none.
	g.build.Abilities["wisdom"] = 10
	if got := ImprovedPotentTempHP(g.sheet(), flame); got != 0 {
		t.Errorf("Wisdom 10: %d", got)
	}
	g.build.Abilities["wisdom"] = 8
	if got := ImprovedPotentTempHP(g.sheet(), flame); got != 0 {
		t.Errorf("Wisdom 8: %d", got)
	}
	// Not before level 13 or with Divine Strike chosen.
	for name, level := range map[string]int{"level 13": 13, "Divine Strike": 14} {
		other := clericCaster(resourceBuild(t, "cleric", level, 10), SacredFlameSpell)
		other.build.Features.BlessedStrikes = "potent-spellcasting"
		if name == "Divine Strike" {
			other.build.Features.BlessedStrikes = BlessedStrikesDivine
		}
		s := other.sheet()
		if HasFeature(s, FeatureClericImprovedPotent) || ImprovedPotentTempHP(s, flame) != 0 || len(choices(s)) != 0 {
			t.Errorf("%s: %v", name, choices(s))
		}
	}
}

// #557: learning cantrips and spells within the table's counts, replacing one
// cantrip for each Cleric level, and replacing the prepared spells after a
// completed Long Rest.
func TestClericChoicesFollowTheCountsAndTheRest(t *testing.T) {
	g := clericCaster(resourceBuild(t, "cleric", 3, 10), GuidanceSpell, SacredFlameSpell, CureWoundsSpell, CommandSpell)
	b := g.fresh()
	apply := func(b *Build, level int, entry string) (*Build, *ClericChoice, error) {
		return ApplyClericChoice(b, level, entry)
	}
	// Three cantrips are the table's count at level 3: a fourth waits for level 4.
	next, c, err := apply(&b, 3, "learn-cantrip/"+ResistanceSpell)
	if err != nil || !slices.Equal(c.Added, []string{ResistanceSpell}) || len(next.Casting.SpellCohort.Spells) != 5 || len(b.Casting.SpellCohort.Spells) != 4 {
		t.Fatalf("learn-cantrip: %+v %v", c, err)
	}
	if _, _, err := apply(next, 3, "learn-cantrip/"+ThaumaturgySpell); err == nil {
		t.Error("a fourth cantrip at level 3")
	}
	if _, _, err := apply(next, 4, "learn-cantrip/"+ThaumaturgySpell); err != nil {
		t.Errorf("a fourth cantrip at level 4: %v", err)
	}
	// Prepared spells: 6 at level 3, each of a level with a slot (1 and 2).
	for entry, ok := range map[string]bool{
		"learn-spell/" + DetectMagicID:        true,
		"learn-spell/" + AidSpell:             true,
		"learn-spell/" + RevivifySpell:        false, // level 3 slot
		"learn-spell/" + FireballSpell:        false, // not a Cleric spell
		"learn-spell/" + CureWoundsSpell:      false, // already prepared
		"learn-spell/" + SacredFlameSpell:     false, // a cantrip
		"learn-cantrip/" + CureWoundsSpell:    false, // not a cantrip
		"learn-cantrip/" + GuidanceSpell:      false, // already prepared
		"learn-cantrip/":                      false,
		"learn-cantrip/a/b":                   false,
		"learn-fireball/" + FireballSpell:     false,
		"swap-cantrip/" + GuidanceSpell:       false,
		"prepare-spells/" + CureWoundsSpell:   false, // no Long Rest
		"swap-cantrip/" + GuidanceSpell + "/": false,
	} {
		if _, _, err := apply(&b, 3, entry); (err == nil) != ok {
			t.Errorf("%s: %v", entry, err)
		}
	}
	// One cantrip may be replaced for each Cleric level.
	swapped, c, err := apply(&b, 3, "swap-cantrip/"+GuidanceSpell+"/"+ResistanceSpell)
	if err != nil || !slices.Equal(c.Removed, []string{GuidanceSpell}) || !slices.Contains(swapped.Casting.SpellCohort.Spells, ResistanceSpell) || swapped.Features.ClericCantripReplacedAt != 3 {
		t.Fatalf("swap-cantrip: %+v %v", c, err)
	}
	if _, _, err := apply(swapped, 3, "swap-cantrip/"+SacredFlameSpell+"/"+ThaumaturgySpell); err == nil {
		t.Error("a second replacement at the same level")
	}
	if _, _, err := apply(swapped, 4, "swap-cantrip/"+SacredFlameSpell+"/"+ThaumaturgySpell); err != nil {
		t.Errorf("a replacement at the next level: %v", err)
	}
	for _, entry := range []string{"swap-cantrip/" + CureWoundsSpell + "/" + ThaumaturgySpell, "swap-cantrip/" + GuidanceSpell + "/" + GuidanceSpell, "swap-cantrip/" + ThaumaturgySpell + "/" + ResistanceSpell, "swap-cantrip/" + GuidanceSpell + "/" + CureWoundsSpell} {
		if _, _, err := apply(&b, 3, entry); err == nil {
			t.Errorf("%s accepted", entry)
		}
	}

	// Replacing prepared spells needs a completed Long Rest after the last
	// preparation, replaces any number at once and keeps the cantrips.
	rest := 500
	g.build.Features.LastLongRest = &rest
	b = g.fresh()
	full := "prepare-spells/" + AidSpell + "," + DetectMagicID + "," + CommandSpell
	prepared, c, err := apply(&b, 3, full)
	if err != nil || !slices.Equal(c.Added, []string{AidSpell, DetectMagicID}) || !slices.Equal(c.Removed, []string{CureWoundsSpell}) || prepared.Features.SpellsPreparedRest == nil || *prepared.Features.SpellsPreparedRest != 500 {
		t.Fatalf("prepare-spells: %+v %v", c, err)
	}
	if !slices.Contains(prepared.Casting.SpellCohort.Spells, GuidanceSpell) || slices.Contains(prepared.Casting.SpellCohort.Spells, CureWoundsSpell) {
		t.Fatalf("spells after: %v", prepared.Casting.SpellCohort.Spells)
	}
	// Once for the rest, and not again until another one completes.
	if _, _, err := apply(prepared, 3, "prepare-spells/"+CureWoundsSpell); err == nil {
		t.Error("a second preparation for the same Long Rest")
	}
	later := 900
	prepared.Features.LastLongRest = &later
	if _, _, err := apply(prepared, 3, "prepare-spells/"+CureWoundsSpell); err != nil {
		t.Errorf("a preparation after the next Long Rest: %v", err)
	}
	for _, entry := range []string{
		"prepare-spells/" + AidSpell + "," + AidSpell,
		"prepare-spells/" + RevivifySpell,
		"prepare-spells/" + FireballSpell,
		"prepare-spells/" + SacredFlameSpell,
		"prepare-spells/" + CureWoundsSpell + "," + CommandSpell + "," + AidSpell + "," + DetectMagicID + "," + DetectEvilGoodSpell + "," + DetectPoisonSpell + "," + AugurySpell,
		"prepare-spells/" + CureWoundsSpell + "," + CommandSpell, // no change in the leveled list
		"prepare-spells/,",
	} {
		b = g.fresh()
		if _, _, err := apply(&b, 3, entry); err == nil {
			t.Errorf("%s accepted", entry)
		}
	}
	// A Life Domain spell is already prepared: it is never learned or counted.
	life := lifeCleric(t, 3, GuidanceSpell)
	lb := life.fresh()
	if _, _, err := apply(&lb, 3, "learn-spell/"+CureWoundsSpell); err == nil {
		t.Error("learned a domain spell")
	}
	// Another class, an unentitled Cleric or a missing level gets nothing.
	other := resourceBuild(t, "druid", 3, 10)
	other.build.Casting = &CastingBuild{SpellCohort: &SpellCohortFixture{Profile: DruidCastProfile, Entitled: true}}
	ob := other.fresh()
	if _, _, err := apply(&ob, 3, "learn-spell/"+CureWoundsSpell); err == nil {
		t.Error("a Druid chose a Cleric spell")
	}
	if _, _, err := apply(&b, 0, "learn-spell/"+CureWoundsSpell); err == nil {
		t.Error("level 0")
	}
}

// A saved preparation or replacement record is unreadable for a class that has
// none, or past what the Cleric reached.
func TestClericPreparationRecordsAreValidated(t *testing.T) {
	rest := 500
	for name, edit := range map[string]func(*featureBuild){
		"a replacement level past the Cleric's": func(g *featureBuild) { g.build.Features.ClericCantripReplacedAt = 4 },
		"a negative replacement level":          func(g *featureBuild) { g.build.Features.ClericCantripReplacedAt = -1 },
		"a preparation with no Long Rest":       func(g *featureBuild) { g.build.Features.SpellsPreparedRest = &rest },
		"a preparation after the Long Rest": func(g *featureBuild) {
			later := 900
			g.build.Features.LastLongRest, g.build.Features.SpellsPreparedRest = &rest, &later
		},
	} {
		g := clericCaster(resourceBuild(t, "cleric", 3, 10), CureWoundsSpell)
		edit(g)
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected", name)
		}
	}
	g := resourceBuild(t, "fighter", 3, 10)
	g.build.Features.ClericCantripReplacedAt = 1
	if _, err := g.project(); err == nil {
		t.Error("a Fighter with a Cleric record projected")
	}
	ok := clericCaster(resourceBuild(t, "cleric", 3, 10), CureWoundsSpell)
	ok.build.Features.LastLongRest, ok.build.Features.SpellsPreparedRest, ok.build.Features.ClericCantripReplacedAt = &rest, &rest, 3
	if _, err := ok.project(); err != nil {
		t.Errorf("a valid record: %v", err)
	}
}

// #560: a Thaumaturge prepares one extra Cleric cantrip outside the table's
// count and adds its Wisdom modifier, at least +1, to Intelligence (Arcana)
// and Intelligence (Religion) checks and no other.
func TestThaumaturgeExtraCantripAndIntelligenceCheckBonus(t *testing.T) {
	cantrips := []string{GuidanceSpell, SacredFlameSpell, ResistanceSpell, ThaumaturgySpell}
	order := func(name string, wisdom int, spells ...string) *featureBuild {
		g := clericCaster(resourceBuild(t, "cleric", 3, 10), spells...)
		g.build.Abilities["wisdom"] = wisdom
		g.build.Features.DivineOrder = name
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
	// Four cantrips at level 3 need the order; the table's count is three.
	if _, err := order("", 16, cantrips...).project(); err == nil {
		t.Error("four cantrips with no order")
	}
	if _, err := order(DivineOrderProtector, 16, cantrips...).project(); err == nil {
		t.Error("four cantrips as a Protector")
	}
	thaumaturge := order(DivineOrderThaumaturge, 16, cantrips...)
	if sheet := thaumaturge.sheet(); !HasFeature(sheet, DivineOrderThaumaturge) || len(sheet.Spellcasting.Spells) != 4 {
		t.Fatalf("Thaumaturge: %+v", sheet.Capabilities)
	}
	// Wisdom 16 is +3, added to Arcana and Religion and nothing else.
	plain := order("", 16, cantrips[:3]...)
	for _, name := range []string{"arcana", "religion", "history", "athletics", "insight"} {
		got, sources := skill(thaumaturge, name)
		base, _ := skill(plain, name)
		want := 0
		if name == "arcana" || name == "religion" {
			want = 3
		}
		if got-base != want || slices.Contains(sources, thaumaturgeSource) != (want != 0) {
			t.Errorf("%s: %d against %d without the order; sources %v", name, got, base, sources)
		}
	}
	// A Wisdom modifier below +1 still adds +1.
	low, base := order(DivineOrderThaumaturge, 8, cantrips[:3]...), order("", 8, cantrips[:3]...)
	if got, _ := skill(low, "religion"); got-func() int { v, _ := skill(base, "religion"); return v }() != 1 {
		t.Errorf("Wisdom 8: %d", got)
	}
	// The order exists for the Cleric only, and only these two.
	for name, edit := range map[string]func(*featureBuild){
		"another order": func(g *featureBuild) { g.build.Features.DivineOrder = "warden" },
		"a Fighter's":   func(g *featureBuild) { g.build.Class, g.build.Features.DivineOrder = "fighter", DivineOrderThaumaturge },
	} {
		g := resourceBuild(t, "cleric", 3, 10)
		edit(g)
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected", name)
		}
	}
}
