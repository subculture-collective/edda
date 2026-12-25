package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// arcaneCaster gives a class feature Sorcerer or Wizard the cast entitlement
// with every component available.
func arcaneCaster(g *featureBuild, spells ...string) *featureBuild {
	g.build.Casting = &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: ArcaneCastProfile, Entitled: true, Spells: spells}}
	return g
}

func arcaneWizard(t *testing.T, level int, book *WizardSpellbook) *featureBuild {
	t.Helper()
	g := wizardAt(t, level)
	g.build.Abilities["intelligence"] = 16
	g.build.Features.Spellbook = book
	return arcaneCaster(g)
}

// fresh is a deep copy of the fixture's build, so a cast changes only it.
func (f *featureBuild) fresh() Build {
	f.t.Helper()
	raw, err := json.Marshal(f.build)
	if err != nil {
		f.t.Fatal(err)
	}
	var b Build
	if err := json.Unmarshal(raw, &b); err != nil {
		f.t.Fatal(err)
	}
	return b
}

func spellNamed(sheet *CharacterSheet, id string) *Spell {
	for i := range sheet.Spellcasting.Spells {
		if sheet.Spellcasting.Spells[i].ID == id {
			return &sheet.Spellcasting.Spells[i]
		}
	}
	return nil
}

func TestSorcererListIsTheOneHundredThirtyEightPrintedEntries(t *testing.T) {
	if n := SorcererSpellCount(); n != 138 {
		t.Fatalf("Sorcerer list has %d entries", n)
	}
	for id, level := range map[string]int{"fire-bolt": 0, "sorcerous-burst": 0, "burning-hands": 1, "detect-magic": 1, "web": 2, "fireball": 3, "insect-plague": 5, "wish": 9} {
		if s, ok := SorcererListSpell(id); !ok || s.Level != level {
			t.Errorf("%s: %+v %v", id, s, ok)
		}
	}
	// Wizard-only and Cleric spells are not on it.
	for _, id := range []string{"gentle-repose", "locate-object", "sacred-flame", "cure-wounds", "find-familiar"} {
		if _, ok := SorcererListSpell(id); ok {
			t.Errorf("%s is listed", id)
		}
	}
	if s, _ := SorcererListSpell("detect-magic"); !s.Ritual || !s.Concentration {
		t.Errorf("Detect Magic flags: %+v", s)
	}
}

func TestSorcererCastsWithCharismaFromItsOwnSlots(t *testing.T) {
	g := arcaneCaster(sorcerer(t, 5, 16), FireBoltSpell, BurningHandsSpell, DetectMagicID, FireballSpell)
	sheet := g.sheet()
	if !IsSpellCohortFixture(sheet) || sheet.Spellcasting.Ability != "charisma" || sheet.Spellcasting.Modifier.Value != 3 {
		t.Fatalf("spellcasting: %+v", sheet.Spellcasting)
	}
	if s := spellNamed(sheet, FireballSpell); s == nil || !s.Prepared || !slices.Equal(s.SlotLevels, []int{3}) || !s.ComponentsAvailable {
		t.Fatalf("Fireball entry: %+v", s)
	}
	if !HasFeature(sheet, FeatureSorcererSpellcasting) {
		t.Fatal("Spellcasting is not playable")
	}
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, BurningHandsSpell, 1, "cast-1", 100)
	if err != nil || r.SlotLevel != 1 || r.SlotsBefore != 9 || r.SlotsAfter != 8 || !slices.Equal(b.Features.SlotsSpent, []int{1}) {
		t.Fatalf("Burning Hands: %+v %v %v", r, err, b.Features.SlotsSpent)
	}
	// Detect Magic as a Ritual spends no slot and takes 10 minutes longer.
	b = g.fresh()
	r, err = BeginCohortCast(&b, sheet, DetectMagicID+":"+CohortRitual, 0, "cast-2", 100)
	if err != nil || r.SlotLevel != 0 || r.TimeAfter != 706 || b.Features.SlotsSpent != nil {
		t.Fatalf("ritual: %+v %v", r, err)
	}
	for _, c := range []struct {
		entry string
		slot  int
	}{
		{DetectMagicID + ":" + CohortRitual, 1}, // no upcast Ritual
		{LightningBoltSpell, 3},                 // not prepared
		{FireballSpell, 2},                      // below its level
		{FireballSpell + ":" + CohortSignature, 3},
	} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, c.entry, c.slot, "cast-x", 100); err == nil {
			t.Errorf("%s at %d cast", c.entry, c.slot)
		}
	}
	// A spent level 3 pool refuses Fireball at level 3.
	g.build.Features.SlotsSpent = []int{0, 0, 2}
	b = g.fresh()
	if _, err := BeginCohortCast(&b, g.sheet(), FireballSpell, 3, "cast-y", 100); err == nil {
		t.Error("cast without a slot")
	}
}

func TestSorcererEntitlementNegatives(t *testing.T) {
	for name, spells := range map[string][]string{
		"not on the list":    {GentleReposeSpell},
		"Cleric spell":       {SacredFlameSpell},
		"repeat":             {FireballSpell, FireballSpell},
		"above its slots":    {ConeOfColdSpell},
		"too many cantrips":  {FireBoltSpell, RayOfFrostSpell, ShockingGraspSpell, AcidSplashSpell, MendingSpell, "light"},
		"not a cohort spell": {"phantasmal-force"},
	} {
		g := arcaneCaster(sorcerer(t, 5, 16), spells...)
		if _, err := g.project(); err == nil {
			t.Errorf("%s: projected", name)
		}
	}
	g := arcaneCaster(sorcerer(t, 5, 16), FireballSpell)
	g.build.Casting.SpellCohort.Slots[0] = 2
	if _, err := g.project(); err == nil {
		t.Error("slots outside the feature ledger projected")
	}
	g = arcaneCaster(sorcerer(t, 5, 16), FireballSpell)
	g.build.Casting.SpellCohort.Profile = SpellCohortProfile
	if _, err := g.project(); err == nil {
		t.Error("Cleric profile projected")
	}
	// Without the entitlement nothing casts.
	g = sorcerer(t, 5, 16)
	sheet := g.sheet()
	b := g.fresh()
	if sheet.Spellcasting != nil || IsSpellCohortFixture(sheet) {
		t.Fatal("unentitled Sorcerer casts")
	}
	if _, err := BeginCohortCast(&b, sheet, FireballSpell, 3, "cast", 0); err == nil {
		t.Error("unentitled cast")
	}
}

func TestFlexibleCastingConvertsSlotsAndPoints(t *testing.T) {
	g := sorcerer(t, 5, 16)
	g.build.Features.SorceryPointsSpent = 5
	sheet := g.sheet()
	r, err := UseFlexibleCasting(&g.build, sheet, FlexibleToPoints, 3)
	if err != nil || r.PointsBefore != 0 || r.PointsAfter != 3 || r.SlotsAfter != 1 || g.build.Features.SorceryPointsSpent != 2 || !slices.Equal(g.build.Features.SlotsSpent, []int{0, 0, 1}) {
		t.Fatalf("slot to points: %+v %v %+v", r, err, g.build.Features)
	}
	// The gain stops at the pool's maximum.
	sheet = g.sheet()
	if r, err = UseFlexibleCasting(&g.build, sheet, FlexibleToPoints, 3); err != nil || r.PointsAfter != 5 || g.build.Features.SorceryPointsSpent != 0 {
		t.Fatalf("capped: %+v %v", r, err)
	}
	sheet = g.sheet()
	for _, slot := range []int{1, 0, 10} {
		if reason := FlexibleCastingReason(&g.build, sheet, FlexibleToPoints, slot); reason == "" {
			t.Errorf("full pool or bad slot %d converts", slot)
		}
	}
	// Five points create one level 3 slot at Sorcerer level 5.
	r, err = UseFlexibleCasting(&g.build, sheet, FlexibleToSlot, 3)
	if err != nil || r.PointsAfter != 0 || r.SlotsBefore != 0 || r.SlotsAfter != 1 || !slices.Equal(g.build.Features.CreatedSlots, []int{0, 0, 1}) {
		t.Fatalf("points to slot: %+v %v %+v", r, err, g.build.Features)
	}
	sheet = g.sheet()
	if got := resourceMap(sheet); got["created-slot-3"] != "1/1" || got[ResourceSorceryPoints] != "0/5" {
		t.Fatalf("created slot: %v", got)
	}
	if reason := FlexibleCastingReason(&g.build, sheet, FlexibleToSlot, 1); !strings.Contains(reason, "costs 2") {
		t.Errorf("insufficient points: %q", reason)
	}
	// A cast spends the created slot first.
	arcaneCaster(g, FireballSpell)
	sheet = g.sheet()
	b := g.fresh()
	if _, err := BeginCohortCast(&b, sheet, FireballSpell, 3, "cast", 0); err != nil || b.Features.CreatedSlots != nil || !slices.Equal(b.Features.SlotsSpent, []int{0, 0, 2}) {
		t.Fatalf("cast with created slot: %v %+v", err, b.Features)
	}
	// A Long Rest takes created slots away.
	g.build.Features.CreatedSlots = []int{1}
	sheet = g.sheet()
	changes := RecoverClassResources(&g.build, sheet, &RechargeEvent{Event: LongRestCompleted})
	if g.build.Features.CreatedSlots != nil || !slices.ContainsFunc(changes, func(c ResourceChange) bool { return c.ID == "created-slot-1" && c.After == 0 }) {
		t.Fatalf("long rest: %+v %+v", changes, g.build.Features)
	}
	g.build.Features.CreatedSlots = []int{1}
	if RecoverClassResources(&g.build, sheet, &RechargeEvent{Event: RestCompleted}); !slices.Equal(g.build.Features.CreatedSlots, []int{1}) {
		t.Fatal("a Short Rest removed a created slot")
	}
}

func TestFlexibleCastingRefusals(t *testing.T) {
	g := sorcerer(t, 4, 16)
	sheet := g.sheet()
	for _, c := range []struct {
		kind string
		slot int
		want string
	}{
		{FlexibleToSlot, 3, "Sorcerer level 5"},
		{FlexibleToSlot, 6, "level 1 to 5"},
		{FlexibleToSlot, 0, "level 1 to 5"},
		{"flexible-casting-other", 1, "Unknown"},
	} {
		if reason := FlexibleCastingReason(&g.build, sheet, c.kind, c.slot); !strings.Contains(reason, c.want) {
			t.Errorf("%s %d: %q", c.kind, c.slot, reason)
		}
	}
	// The creation costs exactly the table.
	for level, want := range map[int][2]int{1: {2, 2}, 2: {3, 3}, 3: {5, 5}, 4: {6, 7}, 5: {7, 9}} {
		if points, minimum := CreatedSlotCost(level); points != want[0] || minimum != want[1] {
			t.Errorf("level %d: %d points, Sorcerer level %d", level, points, minimum)
		}
	}
	// A level 1 Sorcerer has no Font of Magic, and other classes none at all.
	for _, other := range []*featureBuild{sorcerer(t, 1, 16), wizardAt(t, 5)} {
		if reason := FlexibleCastingReason(&other.build, other.sheet(), FlexibleToPoints, 1); reason == "" {
			t.Errorf("%s converts", other.name)
		}
	}
	g.build.Features.CreatedSlots = []int{0, 0, 0, 0, 0, 1}
	if _, err := g.project(); err == nil {
		t.Error("a created level 6 slot projected")
	}
	w := wizardAt(t, 5)
	w.build.Features.CreatedSlots = []int{1}
	if _, err := w.project(); err == nil {
		t.Error("a Wizard's created slot projected")
	}
}

func TestWizardCastsPreparedSpellsAndRitualsFromItsBook(t *testing.T) {
	book := &WizardSpellbook{Cantrips: []string{FireBoltSpell, RayOfFrostSpell, ShockingGraspSpell, AcidSplashSpell}, Book: []string{BurningHandsSpell, DetectMagicID, SleepSpell, FogCloudSpell, FireballSpell, WebSpell}, Prepared: []string{BurningHandsSpell, FireballSpell}}
	g := arcaneWizard(t, 5, book)
	sheet := g.sheet()
	if sheet.Spellcasting.Ability != "intelligence" || sheet.Spellcasting.Modifier.Value != 3 {
		t.Fatalf("spellcasting: %+v", sheet.Spellcasting)
	}
	if s := spellNamed(sheet, DetectMagicID); s == nil || s.Prepared || !s.ChoiceRequired || len(s.Choices) != 1 || s.Choices[0].ID != CohortRitual {
		t.Fatalf("book Ritual entry: %+v", s)
	}
	if spellNamed(sheet, SleepSpell) != nil {
		t.Fatal("an unprepared non-Ritual book spell is offered")
	}
	b := g.fresh()
	if r, err := BeginCohortCast(&b, sheet, BurningHandsSpell, 2, "cast", 0); err != nil || r.SlotLevel != 2 || !slices.Equal(b.Features.SlotsSpent, []int{0, 1}) {
		t.Fatalf("Burning Hands: %+v %v", r, err)
	}
	b = g.fresh()
	r, err := BeginCohortCast(&b, sheet, DetectMagicID+":"+CohortRitual, 0, "cast", 0)
	if err != nil || r.SlotLevel != 0 || r.TimeAfter != 606 || !slices.Contains(r.SourceIDs, ritualAdeptSource) {
		t.Fatalf("Ritual Adept: %+v %v", r, err)
	}
	for _, entry := range []string{DetectMagicID, SleepSpell, MistyStepSpell, FireballSpell + ":" + CohortMastery} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, entry, max(1, map[string]int{FireballSpell + ":" + CohortMastery: 3}[entry]), "cast", 0); err == nil {
			t.Errorf("%s cast", entry)
		}
	}
	// A Wizard names no spells in the entitlement: the book is the list.
	g.build.Casting.SpellCohort.Spells = []string{FireballSpell}
	if _, err := g.project(); err == nil {
		t.Error("Wizard entitlement spells projected")
	}
}

func TestWizardMasteryAndSignatureCastWithoutASlot(t *testing.T) {
	book := wizardBook(20)
	book.Book = append(book.Book, WebSpell, FireballSpell, LightningBoltSpell)
	book.Prepared = slices.DeleteFunc(book.Prepared, func(id string) bool { return id == BurningHandsSpell })
	if !slices.Contains(book.Book, BurningHandsSpell) {
		book.Book = append(book.Book, BurningHandsSpell)
	}
	book.Mastery = []string{BurningHandsSpell, WebSpell}
	book.Signature = []string{FireballSpell, LightningBoltSpell}
	g := arcaneWizard(t, 20, book)
	sheet := g.sheet()
	if got := resourceMap(sheet); got[ResourceSignatureFirst] != "1/1" || got[ResourceSignatureSecond] != "1/1" {
		t.Fatalf("Signature resources: %v", got)
	}
	slots := totalCastSlots(sheet)
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, BurningHandsSpell+":"+CohortMastery, 1, "cast", 0)
	if err != nil || r.SlotLevel != 1 || r.SlotsAfter != slots || b.Features.SlotsSpent != nil {
		t.Fatalf("Mastery: %+v %v", r, err)
	}
	// A higher level spends a slot as an ordinary casting.
	b = g.fresh()
	if _, err := BeginCohortCast(&b, sheet, BurningHandsSpell+":"+CohortMastery, 2, "cast", 0); err == nil {
		t.Error("free upcast")
	}
	if _, err := BeginCohortCast(&b, sheet, BurningHandsSpell, 2, "cast", 0); err != nil || !slices.Equal(b.Features.SlotsSpent, []int{0, 1}) {
		t.Fatalf("slot upcast: %v %v", err, b.Features.SlotsSpent)
	}
	// Each Signature Spell has its own free cast.
	b = g.fresh()
	if _, err := BeginCohortCast(&b, sheet, FireballSpell+":"+CohortSignature, 3, "cast", 0); err != nil || b.Features.SignatureFirstSpent != 1 || b.Features.SignatureSecondSpent != 0 || b.Features.SlotsSpent != nil {
		t.Fatalf("first Signature: %v %+v", err, b.Features)
	}
	g.build = b
	sheet = g.sheet()
	if CohortAccessReason(&b, mustCohort(t, FireballSpell), CohortSignature, 3) == "" {
		t.Error("second free Fireball before a rest")
	}
	if _, err := BeginCohortCast(&b, sheet, LightningBoltSpell+":"+CohortSignature, 3, "cast", 0); err != nil || b.Features.SignatureSecondSpent != 1 {
		t.Fatalf("second Signature: %v %+v", err, b.Features)
	}
	for _, c := range []struct {
		entry string
		slot  int
	}{{LightningBoltSpell + ":" + CohortSignature, 4}, {WebSpell + ":" + CohortSignature, 3}, {FireballSpell + ":" + CohortMastery, 3}} {
		b := g.fresh()
		if _, err := BeginCohortCast(&b, sheet, c.entry, c.slot, "cast", 0); err == nil {
			t.Errorf("%s at %d cast", c.entry, c.slot)
		}
	}
	// A Short Rest restores both free casts.
	changes := RecoverClassResources(&b, sheet, &RechargeEvent{Event: RestCompleted})
	if b.Features.SignatureFirstSpent != 0 || b.Features.SignatureSecondSpent != 0 || len(changes) != 2 {
		t.Fatalf("short rest: %+v %+v", changes, b.Features)
	}
}

func TestClericCannotUseFreeCasts(t *testing.T) {
	spell := mustCohort(t, FireballSpell)
	b := &Build{Class: "cleric", Casting: &CastingBuild{SpellCohort: &SpellCohortFixture{Profile: SpellCohortProfile, Entitled: true, Spells: []string{FireballSpell}}}}
	if CohortAccessReason(b, spell, CohortSignature, 3) == "" || CohortAccessReason(b, spell, "", 3) != "" {
		t.Error("Cleric free cast")
	}
}

func mustCohort(t *testing.T, id string) CohortSpell {
	t.Helper()
	s, ok := CohortSpellByID(id)
	if !ok {
		t.Fatalf("no cohort spell %s", id)
	}
	return s
}
