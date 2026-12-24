package srd521

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// warlockCaster gives a class feature Warlock the cast entitlement with every
// component available, Charisma 16 and these invocations.
func warlockCaster(g *featureBuild, invocations []string, spells ...string) *featureBuild {
	g.build.Casting = &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: WarlockCastProfile, Entitled: true, Spells: spells}}
	g.build.Features.Invocations = invocations
	return g
}

func TestWarlockSpellListIsThePrintedList(t *testing.T) {
	list := WarlockSpellList()
	if len(list) != 72 {
		t.Fatalf("%d entries", len(list))
	}
	var counts [10]int
	for _, s := range list {
		counts[s.Level]++
	}
	if counts != WarlockSpellCounts {
		t.Fatalf("per level %v", counts)
	}
	for id, want := range map[string]bool{"eldritch-blast": true, "chill-touch": true, "hex": true, "charm-person": true, "circle-of-death": true, "power-word-kill": true, "mind-spike": true, "mage-armor": false, "cure-wounds": false, "fireball": false, "speak-with-dead": false} {
		if _, got := WarlockListSpell(id); got != want {
			t.Errorf("%s on the list: %t", id, got)
		}
	}
	// Each entry matches its pinned spell record's level and lists.
	if got := warlockRecords(t); len(got) != len(list) {
		t.Fatalf("%d of %d entries match a Warlock spell record", len(got), len(list))
	}
}

// warlockRecords are the pinned spell records that name the Warlock list.
func warlockRecords(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("testdata/spells_*.json")
	if err != nil || len(files) == 0 {
		t.Fatal("no spell records", err)
	}
	var out []string
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var batch struct {
			Records []struct {
				ID    string   `json:"id"`
				Level int      `json:"level"`
				Lists []string `json:"lists"`
			} `json:"records"`
		}
		if err := json.Unmarshal(raw, &batch); err != nil {
			t.Fatal(err)
		}
		for _, r := range batch.Records {
			id := strings.TrimPrefix(r.ID, prefix+"spells/")
			if listed, ok := WarlockListSpell(id); slices.Contains(r.Lists, "warlock") && ok && listed.Level == r.Level {
				out = append(out, id)
			}
		}
	}
	return out
}

// #1489, #1487: the Warlock table's columns and its Pact Magic slots, all of
// one level, listed as that level's spell slots.
func TestWarlockTableAndPactMagicSlots(t *testing.T) {
	for _, want := range []struct{ level, invocations, cantrips, prepared, slots, slotLevel int }{
		{1, 1, 2, 2, 1, 1}, {2, 3, 2, 3, 2, 1}, {3, 3, 2, 4, 2, 2}, {5, 5, 3, 6, 2, 3}, {7, 6, 3, 8, 2, 4}, {9, 7, 3, 10, 2, 5}, {10, 7, 4, 10, 2, 5}, {11, 7, 4, 11, 3, 5}, {17, 9, 4, 14, 4, 5}, {20, 10, 4, 15, 4, 5},
	} {
		if InvocationCount(want.level) != want.invocations || WarlockCantrips(want.level) != want.cantrips || WarlockPreparedCount(want.level) != want.prepared || PactSlots(want.level) != want.slots || PactSlotLevel(want.level) != want.slotLevel {
			t.Errorf("level %d columns", want.level)
		}
	}
	for level := 1; level <= 20; level++ {
		g := resourceBuild(t, "warlock", level, 16)
		sheet := g.sheet()
		if sheet.Scope != "warlock-"+itoa(level)+"-features-isolated-fixture" || sheet.Saves["charisma"].Value != 3+sheet.Proficiency.Value {
			t.Fatalf("level %d sheet %s", level, sheet.Scope)
		}
		got := resourceMap(sheet)
		slot := "spell-slot-" + itoa(PactSlotLevel(level))
		// Magical Cunning's once-per-Long-Rest use joins at level 2.
		wantResources := min(level, 2)
		if level >= ContactPatronLevel {
			wantResources++
			if got[FeatureContactPatron] != "1/1" {
				t.Fatalf("level %d Contact Patron resource %v", level, got)
			}
		}
		if got[slot] != itoa(PactSlots(level))+"/"+itoa(PactSlots(level)) || len(got) != wantResources || (level >= 2 && got[FeatureMagicalCunning] != "1/1") {
			t.Fatalf("level %d resources %v", level, got)
		}
		if !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == FeaturePactMagic && !c.Playable }) {
			t.Fatalf("level %d: Pact Magic is playable without the cast entitlement", level)
		}
	}
	// More spent slots than the level has is unreadable.
	g := resourceBuild(t, "warlock", 1, 16)
	g.build.Features.PactSlotsSpent = 2
	if _, err := g.project(); err == nil {
		t.Fatal("two spent slots at level 1")
	}
}

// #1487: a Short Rest restores every Pact Magic slot; a Long Rest does too.
func TestPactMagicSlotsReturnOnAShortRest(t *testing.T) {
	g := resourceBuild(t, "warlock", 11, 16)
	g.build.Features.PactSlotsSpent = 3
	g.build.Features.MysticArcanum = []string{CircleOfDeathSpell}
	g.build.Features.ArcanumSixSpent = 1
	r, err := Lifecycle(&g.build, g.sheet(), ShortRest, "", "short", 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	if g.build.Features.PactSlotsSpent != 0 || g.build.Features.ArcanumSixSpent != 1 {
		t.Fatalf("short rest ledger %+v", g.build.Features)
	}
	if want := []ResourceChange{{"spell-slot-5", "Pact Magic slots (level 5)", 0, 3}}; !slices.Equal(r.Recovered, want) || !slices.Contains(r.SourceIDs, pactMagicSource) {
		t.Fatalf("short rest %+v", r)
	}
	g.build.Features.PactSlotsSpent = 1
	if _, err := Lifecycle(&g.build, g.sheet(), LongRest, "", "long", 100, nil); err != nil {
		t.Fatal(err)
	}
	if g.build.Features.PactSlotsSpent != 0 || g.build.Features.ArcanumSixSpent != 0 {
		t.Fatalf("long rest ledger %+v", g.build.Features)
	}
}

// #1487: a Warlock 5 casts Charm Person with Charisma at the Pact Magic slot
// level, 3, using one of its two slots.
func TestWarlockCastsWithPactMagic(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), nil, CharmPersonSpell, ChillTouchSpell, HoldPersonSpell)
	sheet := g.sheet()
	if sheet.Spellcasting.Ability != "charisma" || sheet.Spellcasting.Modifier.Value != 3 || !HasFeature(sheet, FeaturePactMagic) {
		t.Fatalf("spellcasting %+v", sheet.Spellcasting)
	}
	if s := spellNamed(sheet, CharmPersonSpell); s == nil || !slices.Equal(s.SlotLevels, []int{3}) {
		t.Fatalf("Charm Person %+v", s)
	}
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, CharmPersonSpell, 3, "cast-1", 100)
	if err != nil || r.SlotLevel != 3 || r.SlotsBefore != 2 || r.SlotsAfter != 1 || b.Features.PactSlotsSpent != 1 || b.Features.SlotsSpent != nil || !slices.Contains(r.SourceIDs, pactMagicSource) {
		t.Fatalf("Charm Person: %+v %v %+v", r, err, b.Features)
	}
	// No slot of another level exists.
	for _, slot := range []int{1, 2, 4} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, CharmPersonSpell, slot, "cast-2", 100); err == nil {
			t.Fatalf("cast at level %d", slot)
		}
	}
	// An unprepared spell and a spell off the list are refused.
	for _, entry := range []string{InvisibilitySpell, CureWoundsSpell} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, entry, 3, "cast-3", 100); err == nil {
			t.Fatalf("%s cast", entry)
		}
	}
	// With no slot left the cast is refused.
	g.build.Features.PactSlotsSpent = 2
	b = g.fresh()
	if _, err := BeginCohortCast(&b, g.sheet(), CharmPersonSpell, 3, "cast-4", 100); err == nil {
		t.Fatal("cast with no slot")
	}
	// A level 4 spell at Warlock 5, a spell off the list, too many spells.
	for _, spells := range [][]string{{BlightSpell}, {CureWoundsSpell}, {CharmPersonSpell, HoldPersonSpell, InvisibilitySpell, MistyStepSpell, DetectMagicID, FlySpell, VampiricTouchSpell}, {ChillTouchSpell, PoisonSpraySpell, PrestidigitationSpell, ChillTouchSpell}} {
		bad := warlockCaster(resourceBuild(t, "warlock", 5, 16), nil, spells...)
		if _, err := bad.project(); err == nil {
			t.Fatalf("prepared %v", spells)
		}
	}
}

// Advancing keeps a spent Pact Magic slot spent: the ledger counts slots, not
// levels, so a Warlock 2 that becomes 3 still has one of two slots spent.
func TestPactMagicLedgerSurvivesAdvancement(t *testing.T) {
	g := resourceBuild(t, "warlock", 2, 16)
	g.build.Features.PactSlotsSpent = 1
	g.xp = clericLevelXP[3]
	if _, err := Advance(&g.build, g.sheet(), 2, "fixed", nil); err != nil {
		t.Fatal(err)
	}
	g.level, g.hp = 3, g.hp+7
	if got := resourceMap(g.sheet()); got["spell-slot-2"] != "1/2" {
		t.Fatalf("after advancement %v", got)
	}
}

// #1486, #1502, #1503: invocations are distinct, within the table's count,
// and meet their prerequisites.
func TestEldritchInvocationChoices(t *testing.T) {
	for _, bad := range []struct {
		level       int
		invocations []string
	}{
		{1, []string{"agonizing-blast:chill-touch"}},                                // level 2 needed
		{2, []string{"agonizing-blast:prestidigitation"}},                           // deals no damage
		{2, []string{"agonizing-blast:poison-spray"}},                               // not known
		{2, []string{"agonizing-blast:fire-bolt"}},                                  // not a Warlock cantrip
		{2, []string{"armor-of-shadows", "armor-of-shadows"}},                       // repeated
		{2, []string{"lessons-of-the-first-ones"}},                                  // not played yet
		{1, []string{"armor-of-shadows", "agonizing-blast:chill-touch"}},            // over the count
		{2, []string{"agonizing-blast:chill-touch", "agonizing-blast:chill-touch"}}, // same cantrip twice
	} {
		g := warlockCaster(resourceBuild(t, "warlock", bad.level, 16), bad.invocations, ChillTouchSpell, PrestidigitationSpell)
		if _, err := g.project(); err == nil {
			t.Errorf("level %d held %v", bad.level, bad.invocations)
		}
	}
	// Without the cast entitlement no cantrip is known.
	g := resourceBuild(t, "warlock", 2, 16)
	g.build.Features.Invocations = []string{"agonizing-blast:chill-touch"}
	if _, err := g.project(); err == nil {
		t.Fatal("Agonizing Blast without a known cantrip")
	}
	g.build.Features.Invocations = []string{"armor-of-shadows"}
	if sheet := g.sheet(); !HasFeature(sheet, FeatureArmorOfShadows) {
		t.Fatal("Armor of Shadows row")
	}
	// Another class can't hold them.
	wizard := resourceBuild(t, "wizard", 2, 16)
	wizard.build.Features.Invocations = []string{"armor-of-shadows"}
	if _, err := wizard.project(); err == nil {
		t.Fatal("a Wizard with an invocation")
	}
}

// #1502: Agonizing Blast adds the Charisma modifier once to the chosen
// cantrip's damage roll, not doubled on a Critical Hit, and nothing to
// another cantrip.
func TestAgonizingBlastAddsCharismaToItsCantrip(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{"agonizing-blast:chill-touch"}, ChillTouchSpell, PoisonSpraySpell)
	sheet := g.sheet()
	if !HasFeature(sheet, "agonizing-blast:chill-touch") {
		t.Fatal("no Agonizing Blast row")
	}
	hit, err := ResolveSpellAttack(sheet, circle(t, ChillTouchSpell), 5, 10, IncomingAttack{}, &waveDice{faces: []int{12, 4, 5}})
	if err != nil || hit.Damage != 4+5+3 || hit.AgonizingBlast != 3 || !slices.Contains(hit.SourceIDs, agonizingBlastSource) {
		t.Fatalf("hit %+v %v", hit, err)
	}
	crit, _ := ResolveSpellAttack(sheet, circle(t, ChillTouchSpell), 5, 30, IncomingAttack{}, &waveDice{faces: []int{20, 1, 1, 1, 1}})
	if crit.Damage != 4+3 {
		t.Fatalf("critical hit %+v", crit)
	}
	miss, _ := ResolveSpellAttack(sheet, circle(t, ChillTouchSpell), 5, 30, IncomingAttack{}, &waveDice{faces: []int{2, 5}})
	if miss.Damage != 0 || miss.AgonizingBlast != 0 {
		t.Fatalf("miss %+v", miss)
	}
	other, _ := ResolveSpellAttack(sheet, circle(t, PoisonSpraySpell), 5, 10, IncomingAttack{}, &waveDice{faces: []int{12, 4, 5}})
	if other.AgonizingBlast != 0 || other.Damage != 9 {
		t.Fatalf("Poison Spray %+v", other)
	}
}

// #1503: Armor of Shadows casts Mage Armor on yourself without a slot; Mage
// Armor has no other casting for the Warlock.
func TestArmorOfShadowsCastsMageArmorWithoutASlot(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 1, 16), []string{"armor-of-shadows"}, CharmPersonSpell)
	sheet := g.sheet()
	s := spellNamed(sheet, MageArmorSpell)
	if s == nil || s.Prepared || !slices.Equal(s.SlotLevels, []int{1}) || !s.ChoiceRequired || len(s.Choices) != 1 || s.Choices[0].ID != CohortShadows {
		t.Fatalf("Mage Armor entry %+v", s)
	}
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, MageArmorSpell+":"+CohortShadows, 1, "cast-1", 100)
	if err != nil || r.SlotLevel != 1 || r.SlotsAfter != r.SlotsBefore || b.Features.PactSlotsSpent != 0 || !slices.Contains(r.SourceIDs, armorOfShadowsSource) {
		t.Fatalf("Armor of Shadows %+v %v", r, err)
	}
	for _, c := range []struct {
		entry string
		slot  int
	}{{MageArmorSpell, 1}, {MageArmorSpell + ":" + CohortShadows, 2}, {CharmPersonSpell + ":" + CohortShadows, 1}} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, sheet, c.entry, c.slot, "cast-2", 100); err == nil {
			t.Fatalf("%s at %d", c.entry, c.slot)
		}
	}
	plain := warlockCaster(resourceBuild(t, "warlock", 1, 16), nil, CharmPersonSpell)
	b = plain.fresh()
	if _, err := BeginCohortCast(&b, plain.sheet(), MageArmorSpell+":"+CohortShadows, 1, "cast-3", 100); err == nil {
		t.Fatal("Mage Armor without the invocation")
	}
}

// #1554-#1557: a Warlock 17 holds one Mystic Arcanum spell of each level 6
// to 9, each with its own use that only a Long Rest restores.
func TestMysticArcanumCastsWithoutASlot(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 17, 16), nil, CharmPersonSpell)
	g.build.Features.MysticArcanum = []string{CircleOfDeathSpell, FingerOfDeathSpell, PowerWordStunSpell, "power-word-kill"}
	sheet := g.sheet()
	got := resourceMap(sheet)
	for _, id := range []string{"mystic-arcanum-6", "mystic-arcanum-7", "mystic-arcanum-8", "mystic-arcanum-9"} {
		if got[id] != "1/1" {
			t.Fatalf("resources %v", got)
		}
	}
	if s := spellNamed(sheet, CircleOfDeathSpell); s == nil || !slices.Equal(s.SlotLevels, []int{6}) || s.Choices[len(s.Choices)-1].ID != CohortArcanum {
		t.Fatalf("Circle of Death %+v", s)
	}
	b := g.fresh()
	r, err := BeginCohortCast(&b, sheet, CircleOfDeathSpell+":"+CohortArcanum, 6, "cast-1", 100)
	if err != nil || r.SlotLevel != 6 || b.Features.ArcanumSixSpent != 1 || b.Features.ArcanumSevenSpent != 0 || b.Features.PactSlotsSpent != 0 || !slices.Contains(r.SourceIDs, mysticArcanumSource) {
		t.Fatalf("Mystic Arcanum %+v %v %+v", r, err, b.Features)
	}
	// Spent, at a higher level, or with a Pact Magic slot: refused.
	g.build.Features.ArcanumSixSpent = 1
	spent := g.sheet()
	for _, c := range []struct {
		entry string
		slot  int
	}{{CircleOfDeathSpell + ":" + CohortArcanum, 6}, {FingerOfDeathSpell + ":" + CohortArcanum, 8}, {FingerOfDeathSpell, 7}, {FingerOfDeathSpell, 5}} {
		b = g.fresh()
		if _, err := BeginCohortCast(&b, spent, c.entry, c.slot, "cast-2", 100); err == nil {
			t.Fatalf("%s at %d", c.entry, c.slot)
		}
	}
	b = g.fresh()
	if _, err := BeginCohortCast(&b, spent, FingerOfDeathSpell+":"+CohortArcanum, 7, "cast-3", 100); err != nil || b.Features.ArcanumSevenSpent != 1 {
		t.Fatalf("Finger of Death %v %+v", err, b.Features)
	}
	// An Arcanum that needs a choice lists it, and that choice is the casting.
	chosen := warlockCaster(resourceBuild(t, "warlock", 17, 16), nil, CharmPersonSpell)
	chosen.build.Features.MysticArcanum = []string{EyebiteSpell, FingerOfDeathSpell, PowerWordStunSpell, ImprisonmentSpell}
	listed := chosen.sheet()
	for _, c := range []struct {
		id, choice string
		slot       int
	}{{EyebiteSpell, "asleep", 6}, {ImprisonmentSpell, PrisonSlumber, 9}} {
		s := spellNamed(listed, c.id)
		if s == nil || !s.ChoiceRequired || !slices.ContainsFunc(s.Choices, func(x SpellChoice) bool { return x.ID == c.choice }) || slices.ContainsFunc(s.Choices, func(x SpellChoice) bool { return x.ID == CohortArcanum }) {
			t.Fatalf("%s on the sheet: %+v", c.id, s)
		}
		b := chosen.fresh()
		if spell := mustCohort(t, c.id); CohortAccessReasonAt(&b, 17, spell, c.choice, c.slot) != "" || !ArcanumCast(&b, spell, c.choice) {
			t.Fatalf("%s: %s", c.id, CohortAccessReasonAt(&b, 17, spell, c.choice, c.slot))
		}
	}
	// Choices off the table are unreadable.
	for _, arcanum := range [][]string{{FingerOfDeathSpell}, {CircleOfDeathSpell, FingerOfDeathSpell, PowerWordStunSpell, "power-word-kill", "gate"}} {
		bad := resourceBuild(t, "warlock", 17, 16)
		bad.build.Features.MysticArcanum = arcanum
		if _, err := bad.project(); err == nil {
			t.Fatalf("arcanum %v", arcanum)
		}
	}
	early := resourceBuild(t, "warlock", 12, 16)
	early.build.Features.MysticArcanum = []string{CircleOfDeathSpell, FingerOfDeathSpell}
	if _, err := early.project(); err == nil {
		t.Fatal("a level 7 arcanum at Warlock 12")
	}
}

// #1497: Dark One's Blessing grants the Charisma modifier plus the Warlock
// level, at least 1, to a Fiend Patron Warlock of level 3 or more.
func TestDarkOnesBlessingTemporaryHitPoints(t *testing.T) {
	for _, c := range []struct {
		level, charisma, want int
		subclass              string
	}{{3, 14, 5, FiendPatron}, {10, 18, 14, FiendPatron}, {3, 1, 1, FiendPatron}, {3, 14, 0, ""}, {2, 14, 0, ""}} {
		g := resourceBuild(t, "warlock", c.level, c.charisma)
		g.build.Features.Subclass = c.subclass
		sheet := g.sheet()
		if got := DarkOnesBlessingTempHP(sheet); got != c.want {
			t.Errorf("level %d Charisma %d: %d, want %d", c.level, c.charisma, got, c.want)
		}
	}
	g := resourceBuild(t, "warlock", 6, 14)
	g.build.Features.Subclass = FiendPatron
	var rows []string
	for _, c := range g.sheet().Capabilities {
		rows = append(rows, c.ID)
	}
	if !slices.Equal(rows, []string{FeatureEldritchInvocations, FeaturePactMagic, FeatureMagicalCunning, FiendPatron, FeatureDarkOnesBlessing, "fiend-spells", FeatureDarkOnesOwnLuck}) {
		t.Fatalf("rows %v", rows)
	}
	g = resourceBuild(t, "warlock", 2, 14)
	g.build.Features.Subclass = FiendPatron
	if _, err := g.project(); err == nil || !strings.Contains(err.Error(), "class feature") {
		t.Fatalf("Fiend Patron at level 2: %v", err)
	}
}

// #1499: a level 6 Fiend Patron Warlock adds 1d10 to a failed saving throw it
// sees, once per roll, with its Charisma modifier in uses (at least one) that
// a Long Rest restores.
func TestDarkOnesOwnLuckOnAFailedSave(t *testing.T) {
	g := resourceBuild(t, "warlock", 6, 16)
	g.build.Features.Subclass = FiendPatron
	sheet := g.sheet()
	if got := resourceMap(sheet)[FeatureDarkOnesOwnLuck]; got != "3/3" || !HasFeature(sheet, FeatureDarkOnesOwnLuck) {
		t.Fatalf("uses %q", got)
	}
	if got := FailedSaveOptions(sheet, nil, 0, nil); !slices.Equal(got, []string{FailedSaveOwnLuck, FailedSaveAccept}) {
		t.Fatalf("options %v", got)
	}
	// Dexterity 14 (+2), no proficiency: d20 8 gives 10 against DC 15.
	effect := SaveDamage{Ability: "dexterity", DC: 15, DCKnown: true, DamageType: "fire", DiceCount: 2, DieSides: 6}
	r, err := ResolveSaveDamage(sheet, effect, &zeroFaces{6, 5, 8})
	if err != nil || r.Outcome != "failure" {
		t.Fatalf("save %+v %v", r, err)
	}
	w, ok := OpenFailedSave(r, "c1", "s1", FailedSaveOptions(sheet, nil, 0, nil))
	if !ok {
		t.Fatal("no window")
	}
	got, err := ResolveFailedSave(sheet, *w, FailedSaveOwnLuck, Conditions{}, "", nil, 0, nil, &zeroFaces{7})
	if err != nil || got.Outcome != "success" || got.OwnLuck == nil || got.OwnLuck.Die != 10 || got.OwnLuck.Roll != 7 || got.Check.Total != r.Check.Total+7 || got.Inspiration != nil {
		t.Fatalf("own luck %+v %v", got, err)
	}
	if !strings.Contains(got.Narrative("Mira"), "Dark One's Own Luck: the d10 rolls 7") {
		t.Errorf("narrative %s", got.Narrative("Mira"))
	}
	// Charisma 8 still gives one use; with none left no option opens.
	low := resourceBuild(t, "warlock", 6, 8)
	low.build.Features.Subclass = FiendPatron
	if got := resourceMap(low.sheet())[FeatureDarkOnesOwnLuck]; got != "1/1" {
		t.Fatalf("minimum %q", got)
	}
	low.build.Features.OwnLuckSpent = 1
	if FailedSaveOptions(low.sheet(), nil, 0, nil) != nil {
		t.Fatal("offered with no use left")
	}
	if _, err := ResolveFailedSave(low.sheet(), *w, FailedSaveOwnLuck, Conditions{}, "", nil, 0, nil, &zeroFaces{7}); err == nil {
		t.Fatal("rolled with no use left")
	}
	// Below level 6, or without the patron, there is no use.
	for _, c := range []struct {
		level    int
		subclass string
	}{{5, FiendPatron}, {6, ""}} {
		b := resourceBuild(t, "warlock", c.level, 16)
		b.build.Features.Subclass = c.subclass
		if _, ok := resourceMap(b.sheet())[FeatureDarkOnesOwnLuck]; ok {
			t.Fatalf("level %d %q has uses", c.level, c.subclass)
		}
		b.build.Features.OwnLuckSpent = 1
		if _, err := b.project(); err == nil {
			t.Fatalf("level %d %q saved a spent use", c.level, c.subclass)
		}
	}
	// A Long Rest restores the uses; a Short Rest doesn't.
	g.build.Features.OwnLuckSpent = 2
	if _, err := Lifecycle(&g.build, g.sheet(), ShortRest, "", "short", 100, nil); err != nil || g.build.Features.OwnLuckSpent != 2 {
		t.Fatalf("short rest %v %+v", err, g.build.Features)
	}
	if _, err := Lifecycle(&g.build, g.sheet(), LongRest, "", "long", 100, nil); err != nil || g.build.Features.OwnLuckSpent != 0 {
		t.Fatalf("long rest %v %+v", err, g.build.Features)
	}
}

// #1593: Eldritch Blast makes one beam, two at character level 5, three at 11
// and four at 17. Each beam is its own attack that rolls one d10 of Force
// damage whatever the level, and Agonizing Blast adds Charisma to each beam.
func TestEldritchBlastBeams(t *testing.T) {
	for level, want := range map[int]int{1: 1, 4: 1, 5: 2, 10: 2, 11: 3, 16: 3, 17: 4, 20: 4} {
		if got := EldritchBlastBeams(level); got != want {
			t.Errorf("level %d: %d beams, want %d", level, got, want)
		}
	}
	if !IsStrikeSpell(EldritchBlastSpell) || StrikeCount(EldritchBlastSpell, 0) != 0 {
		t.Fatal("Eldritch Blast is not a strike spell scaled by level")
	}
	g := warlockCaster(resourceBuild(t, "warlock", 17, 16), []string{"agonizing-blast:eldritch-blast"}, EldritchBlastSpell)
	sheet := g.sheet()
	if s := spellNamed(sheet, EldritchBlastSpell); s == nil || len(s.SlotLevels) != 0 || !s.Playable {
		t.Fatalf("Eldritch Blast %+v", s)
	}
	spell := circle(t, EldritchBlastSpell)
	// A level 17 beam still rolls one d10: 10 Force, plus 3 from Agonizing Blast.
	hit, err := ResolveSpellAttack(sheet, spell, 17, 10, IncomingAttack{}, &waveDice{faces: []int{15, 10}})
	if err != nil || hit.DamageType != "force" || len(hit.DamageDice) != 1 || hit.Damage != 13 || hit.AgonizingBlast != 3 {
		t.Fatalf("beam %+v %v", hit, err)
	}
	// A Critical Hit doubles the die, not Agonizing Blast.
	crit, _ := ResolveSpellAttack(sheet, spell, 17, 30, IncomingAttack{}, &waveDice{faces: []int{20, 4, 5}})
	if len(crit.DamageDice) != 2 || crit.Damage != 4+5+3 {
		t.Fatalf("critical beam %+v", crit)
	}
	// Without Agonizing Blast the beam deals its die alone.
	plain := warlockCaster(resourceBuild(t, "warlock", 17, 16), nil, EldritchBlastSpell).sheet()
	if beam, _ := ResolveSpellAttack(plain, spell, 17, 10, IncomingAttack{}, &waveDice{faces: []int{15, 10}}); beam.Damage != 10 || beam.AgonizingBlast != 0 {
		t.Fatalf("plain beam %+v", beam)
	}
}

// #1490: Magical Cunning restores expended Pact Magic slots up to half the
// maximum, rounded up, once until a Long Rest.
func TestMagicalCunningRestoresHalfThePactSlots(t *testing.T) {
	for _, c := range []struct{ maximum, expended, want int }{{3, 3, 2}, {1, 1, 1}, {2, 2, 1}, {4, 4, 2}, {4, 1, 1}, {3, 0, 0}} {
		if got := MagicalCunningRegain(c.maximum, c.expended, false); got != c.want {
			t.Errorf("%d of %d expended: regains %d, want %d", c.expended, c.maximum, got, c.want)
		}
	}
	// A Warlock 1 has no Magical Cunning.
	g := resourceBuild(t, "warlock", 1, 16)
	g.build.Features.PactSlotsSpent = 1
	if b := g.fresh(); MagicalCunningReason(&b, g.sheet()) == "" {
		t.Fatal("Magical Cunning at Warlock 1")
	}
	g.build.Features.MagicalCunningSpent = 1
	if _, err := g.project(); err == nil {
		t.Fatal("a Warlock 1 spent Magical Cunning")
	}
	// A Warlock 11 has three level 5 slots; with all three spent it regains two.
	g = resourceBuild(t, "warlock", 11, 16)
	if got := resourceMap(g.sheet()); got[FeatureMagicalCunning] != "1/1" {
		t.Fatalf("resources %v", got)
	}
	if b := g.fresh(); !strings.Contains(MagicalCunningReason(&b, g.sheet()), "No Pact Magic slot") {
		t.Fatal("rite with no expended slot")
	}
	g.build.Features.PactSlotsSpent = 3
	b := g.fresh()
	r, err := UseMagicalCunning(&b, g.sheet())
	if err != nil || r.Regained != 2 || r.SlotsBefore != 0 || r.SlotsAfter != 2 || r.SlotLevel != 5 || b.Features.PactSlotsSpent != 1 || b.Features.MagicalCunningSpent != 1 || !slices.Contains(r.SourceIDs, magicalCunningSource) {
		t.Fatalf("rite %+v %v %+v", r, err, b.Features)
	}
	// A second rite before a Long Rest is refused, even with slots expended.
	g.build.Features = b.Features
	g.build.Features.PactSlotsSpent = 3
	if b := g.fresh(); !strings.Contains(MagicalCunningReason(&b, g.sheet()), "Long Rest") {
		t.Fatal("second rite")
	}
	// A Short Rest restores the slots but not the rite; a Long Rest restores both.
	if _, err := Lifecycle(&g.build, g.sheet(), ShortRest, "", "short", 100, nil); err != nil || g.build.Features.MagicalCunningSpent != 1 || g.build.Features.PactSlotsSpent != 0 {
		t.Fatalf("short rest %v %+v", err, g.build.Features)
	}
	if _, err := Lifecycle(&g.build, g.sheet(), LongRest, "", "long", 100, nil); err != nil || g.build.Features.MagicalCunningSpent != 0 {
		t.Fatalf("long rest %v %+v", err, g.build.Features)
	}
	// Another class can't save the rite.
	other := resourceBuild(t, "sorcerer", 5, 16)
	other.build.Features.MagicalCunningSpent = 1
	if _, err := other.project(); err == nil {
		t.Fatal("a Sorcerer spent Magical Cunning")
	}
}

// #1496: Eldritch Master makes Magical Cunning's rite restore every expended
// Pact Magic slot, still once per Long Rest, and only at Warlock level 20.
func TestEldritchMasterRestoresEveryPactSlot(t *testing.T) {
	if MagicalCunningRegain(4, 4, true) != 4 || MagicalCunningRegain(4, 4, false) != 2 || MagicalCunningRegain(4, 0, true) != 0 {
		t.Fatal("regain")
	}
	g := resourceBuild(t, "warlock", EldritchMasterLevel, 16)
	if _, ok := capability(g.sheet(), FeatureEldritchMaster); !ok {
		t.Fatal("no Eldritch Master row at level 20")
	}
	g.build.Features.PactSlotsSpent = 4
	b := g.fresh()
	r, err := UseMagicalCunning(&b, g.sheet())
	if err != nil || r.Regained != 4 || r.SlotsAfter != 4 || b.Features.PactSlotsSpent != 0 || b.Features.MagicalCunningSpent != 1 || !slices.Contains(r.SourceIDs, eldritchMasterSource) {
		t.Fatalf("rite %+v %v %+v", r, err, b.Features)
	}
	// The rite is still once per Long Rest.
	g.build.Features = b.Features
	g.build.Features.PactSlotsSpent = 4
	if b := g.fresh(); !strings.Contains(MagicalCunningReason(&b, g.sheet()), "Long Rest") {
		t.Fatal("second rite")
	}
	// A Warlock 19 regains two of four.
	low := resourceBuild(t, "warlock", EldritchMasterLevel-1, 16)
	if _, ok := capability(low.sheet(), FeatureEldritchMaster); ok {
		t.Fatal("Eldritch Master at level 19")
	}
	low.build.Features.PactSlotsSpent = 4
	b = low.fresh()
	if r, err := UseMagicalCunning(&b, low.sheet()); err != nil || r.Regained != 2 || slices.Contains(r.SourceIDs, eldritchMasterSource) {
		t.Fatalf("level 19 rite %+v %v", r, err)
	}
}

func TestPactMagicNativeCantripReceiptProvenance(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 1, 16), nil, ChillTouchSpell)
	b := g.fresh()
	r, err := BeginCohortCast(&b, g.sheet(), ChillTouchSpell, 0, "pact-cantrip", 100)
	if err != nil || !slices.Contains(r.SourceIDs, PactMagicSource) || b.Features.PactSlotsSpent != 0 || r.SlotsBefore != r.SlotsAfter {
		t.Fatalf("native source %+v %v", r, err)
	}
}
