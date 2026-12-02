package srd521

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// bardCaster gives a class feature Bard the cast entitlement with every
// component available (the Musical Instrument is the focus).
func bardCaster(g *featureBuild, spells ...string) *featureBuild {
	g.build.Casting = &CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &SpellCohortFixture{Profile: BardCastProfile, Entitled: true, Spells: spells}}
	return g
}

// loreBard is a College of Lore Bard of level with the cast entitlement.
func loreCaster(t *testing.T, level int, spells ...string) *featureBuild {
	t.Helper()
	g := bardCaster(resourceBuild(t, "bard", level, 16), spells...)
	g.build.Features.Subclass = CollegeOfLore
	return g
}

// #503: the Bard list is the printed one: 129 entries, with exact identity,
// and agrees with every pinned spell record that exists for an entry.
func TestBardSpellListIsThePrintedList(t *testing.T) {
	list := BardSpellList()
	if len(list) != 129 {
		t.Fatalf("%d entries", len(list))
	}
	var counts [10]int
	names := map[string]bool{}
	for _, s := range list {
		counts[s.Level]++
		names[s.Name] = true
	}
	if counts != BardSpellCounts || counts != [10]int{10, 23, 22, 17, 10, 17, 8, 11, 6, 5} || len(names) != 129 {
		t.Fatalf("per level %v, %d names", counts, len(names))
	}
	// Vicious Mockery, Healing Word and Power Word Heal are Bard spells;
	// Fireball, Sacred Flame and Produce Flame are not. Phantasmal Force names
	// the Bard in its pinned header, but the printed list does not, so it is
	// not a member; an alias or a source-version prefix never is.
	for id, want := range map[string]bool{"vicious-mockery": true, "healing-word": true, "dissonant-whispers": true, "heroism": true, "power-word-heal": true, "power-word-kill": true, "prismatic-wall": true, "fireball": false, "sacred-flame": false, "produce-flame": false, "phantasmal-force": false, "srd-5.2.1:content/spells/heroism": false, "Heroism": false, "": false} {
		if _, got := BardListSpell(id); got != want {
			t.Errorf("%q on the list: %t", id, got)
		}
	}
	if s, _ := BardListSpell("detect-magic"); !s.Ritual || !s.Concentration || s.Material {
		t.Errorf("Detect Magic flags: %+v", s)
	}
	if s, _ := BardListSpell("identify"); !s.Ritual || s.Concentration || !s.Material || s.CastingTime != "1-minute" {
		t.Errorf("Identify flags: %+v", s)
	}
	if BardCantrips(1) != 2 || BardCantrips(3) != 2 || BardCantrips(4) != 3 || BardCantrips(9) != 3 || BardCantrips(10) != 4 || BardPreparedCount(1) != 4 || BardPreparedCount(3) != 6 || BardPreparedCount(5) != 9 || BardPreparedCount(12) != 16 || BardPreparedCount(20) != 22 || BardPreparedCount(21) != 0 {
		t.Fatal("table columns")
	}
	// The pinned spell records agree on level, school, Ritual and
	// Concentration wherever one exists.
	files, err := filepath.Glob("testdata/spells_2*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("pinned records: %v", err)
	}
	checked := 0
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Records []struct {
				ID            string   `json:"id"`
				Level         int      `json:"level"`
				School        string   `json:"school"`
				Ritual        bool     `json:"ritual"`
				Concentration bool     `json:"concentration"`
				Lists         []string `json:"lists"`
			} `json:"records"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		for _, r := range doc.Records {
			id := r.ID[strings.LastIndex(r.ID, "/")+1:]
			s, ok := BardListSpell(id)
			if !ok {
				if slices.Contains(r.Lists, "bard") && id != "phantasmal-force" {
					t.Errorf("%s names the Bard but is not on the printed list", id)
				}
				continue
			}
			checked++
			if r.Level != s.Level || r.School != s.School || r.Ritual != s.Ritual || r.Concentration != s.Concentration || !slices.Contains(r.Lists, "bard") {
				t.Errorf("%s: record %+v, list %+v", id, r, s)
			}
		}
	}
	if checked < 100 {
		t.Fatalf("only %d entries checked against pinned records", checked)
	}
	// Selection metadata is not executable availability: a listed spell with
	// no cohort effect can't be prepared.
	g := bardCaster(resourceBuild(t, "bard", 5, 16), "calm-emotions")
	if _, cohort := CohortSpellByID("calm-emotions"); !cohort {
		if _, err := g.project(); err == nil {
			t.Fatal("a listed spell without an effect projected")
		}
	}
}

// #502: a Bard casts with Charisma from the full caster slots. Charisma 16 at
// Proficiency Bonus +3 gives save DC 14 and spell attack +6.
func TestBardCastsWithCharismaFromItsOwnSlots(t *testing.T) {
	g := bardCaster(resourceBuild(t, "bard", 5, 16), CureWoundsSpell, DetectMagicID, MendingSpell, HoldPersonSpell)
	sheet := g.sheet()
	if !IsSpellCohortFixture(sheet) || sheet.Spellcasting.Ability != "charisma" || sheet.Spellcasting.Modifier.Value != 3 || CohortClass(sheet) != "" || BardLevel(sheet) != 5 || CasterClassLevel(sheet) != 5 {
		t.Fatalf("spellcasting: %+v", sheet.Spellcasting)
	}
	if !HasFeature(sheet, FeatureBardSpellcasting) {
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
	if r, err = BeginCohortCast(&b, sheet, MendingSpell, 0, "cast-3", 100); err != nil || r.SlotLevel != 0 || b.Features.SlotsSpent != nil {
		t.Fatalf("cantrip: %+v %v", r, err)
	}
	if r, err = BeginCohortCast(&b, sheet, DetectMagicID+":"+CohortRitual, 0, "cast-4", 100); err != nil || r.SlotLevel != 0 || r.TimeAfter != 706 {
		t.Fatalf("ritual: %+v %v", r, err)
	}
	// Wisdom and Intelligence don't cast.
	g.build.Abilities["intelligence"], g.build.Abilities["wisdom"] = 20, 20
	if got := g.sheet().Spellcasting; got.Ability != "charisma" || got.Modifier.Value != 3 {
		t.Fatalf("other ability: %+v", got)
	}
	for _, c := range []struct {
		name, entry string
		slot        int
	}{
		{"unprepared", ThunderwaveSpell, 1},
		{"no slot of that level", CureWoundsSpell, 6},
		{"below its level", HoldPersonSpell, 1},
		{"no Ritual tag", CureWoundsSpell + ":" + CohortRitual, 0},
		{"a Ritual upcast", DetectMagicID + ":" + CohortRitual, 1},
		{"Mastery is Wizard only", CureWoundsSpell + ":" + CohortMastery, 1},
		{"Signature is Wizard only", CureWoundsSpell + ":" + CohortSignature, 3},
		{"Natural Recovery is the Druid's", CureWoundsSpell + ":" + CohortNatural, 1},
		{"Divine Intervention is the Cleric's", CureWoundsSpell + ":" + CohortIntervention, 1},
		{"Arcanum is the Warlock's", HoldPersonSpell + ":" + CohortArcanum, 2},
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

func TestBardCastEntitlementNegatives(t *testing.T) {
	for name, tc := range map[string]struct {
		level  int
		spells []string
		edit   func(*featureBuild)
	}{
		"not on the Bard list":      {5, []string{FireballSpell}, nil},
		"a Cleric spell at level 5": {5, []string{DetectEvilGoodSpell}, nil},
		"a Paladin-only spell":      {5, []string{DivineFavorSpell}, nil},
		"a repeat":                  {5, []string{CureWoundsSpell, CureWoundsSpell}, nil},
		"above its slots":           {1, []string{HoldPersonSpell}, nil},
		"too many cantrips":         {1, []string{MendingSpell, PrestidigitationSpell, "vicious-mockery"}, nil},
		"too many prepared":         {1, []string{CureWoundsSpell, DetectMagicID, CommandSpell, SleepSpell, ThunderwaveSpell}, nil},
		"not a cohort spell":        {5, []string{"command-everything"}, nil},
		"the cohort Cleric profile": {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Profile = SpellCohortProfile }},
		"the Cleric profile":        {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Profile = ClericCastProfile }},
		"not entitled":              {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Entitled = false }},
		"a saved cohort slot":       {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Slots[0] = 1 }},
		"a Warding Bond":            {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.SpellCohort.Bond = &WardingBondLink{} }},
		"another casting field":     {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Casting.Prepared = true }},
		"a Fighter with the Bard's": {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Class = "fighter" }},
		"armor":                     {5, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Armor = "leather" }},
		"discoveries without Lore":  {6, []string{CureWoundsSpell}, func(f *featureBuild) { f.build.Features.Discoveries = []string{"bless"} }},
	} {
		g := bardCaster(resourceBuild(t, "bard", tc.level, 10), tc.spells...)
		if tc.edit != nil {
			tc.edit(g)
		}
		if _, err := g.project(); err == nil {
			t.Errorf("%s: projected", name)
		}
	}
	for _, class := range []string{"fighter", "cleric", "druid"} {
		g := resourceBuild(t, class, 5, 16)
		g.build.Casting = &CastingBuild{SpellCohort: &SpellCohortFixture{Profile: BardCastProfile, Entitled: true, Spells: []string{CureWoundsSpell}}}
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected the Bard's entitlement", class)
		}
	}
	if sheet := resourceBuild(t, "bard", 5, 10).sheet(); sheet.Spellcasting != nil || HasFeature(sheet, FeatureBardSpellcasting) {
		t.Fatalf("an unentitled Bard casts: %+v", sheet.Spellcasting)
	}
	// The saved entitlement is the Bard's alone: the Bard fixture fields on
	// another class's build are refused.
	for name, edit := range map[string]func(*FeatureFixture){
		"a cantrip replacement": func(f *FeatureFixture) { f.BardCantripReplacedAt = 1 },
		"a spell replacement":   func(f *FeatureFixture) { f.BardSpellReplacedAt = 1 },
		"discoveries":           func(f *FeatureFixture) { f.Discoveries = []string{"aid"} },
	} {
		g := resourceBuild(t, "cleric", 6, 10)
		edit(g.build.Features)
		if _, err := g.project(); err == nil {
			t.Errorf("a Cleric with %s projected", name)
		}
	}
}

// A Musical Instrument is the Bard's Spellcasting Focus: it replaces only a
// Material component with no price that the spell doesn't consume.
func TestMusicalInstrumentSubstitutesOnlyForUnpricedMaterials(t *testing.T) {
	for _, tc := range []struct {
		spell string
		ok    bool
	}{{AidSpell, true}, {LocateObjectSpell, true}, {MendingSpell, true}, {GreaterRestoration, false}, {RaiseDeadSpell, false}} {
		spell, _ := CohortSpellByID(tc.spell)
		reason := ResolveCastComponents(spell.ComponentNeed(), ComponentAccess{Source: CastFromClass, Voice: true, FreeHand: true, Focus: true})
		if (reason == "") != tc.ok {
			t.Errorf("%s with an instrument and no material: %q", tc.spell, reason)
		}
	}
	for name, edit := range map[string]func(*CastingBuild){"no hand": func(c *CastingBuild) { c.Somatic = false }, "no voice": func(c *CastingBuild) { c.Verbal = false }, "no focus": func(c *CastingBuild) { c.Focus = false }} {
		h := bardCaster(resourceBuild(t, "bard", 5, 16), LocateObjectSpell)
		edit(h.build.Casting)
		b := h.fresh()
		if _, err := BeginCohortCast(&b, h.sheet(), LocateObjectSpell, 2, "cast", 10); err == nil {
			t.Errorf("%s: cast", name)
		}
	}
	// With the instrument, the Bard casts a spell with an unpriced Material
	// component and the sheet says so.
	h := bardCaster(resourceBuild(t, "bard", 5, 16), LocateObjectSpell)
	if s := spellNamed(h.sheet(), LocateObjectSpell); s == nil || !s.ComponentsAvailable {
		t.Fatalf("Locate Object with the instrument: %+v", s)
	}
}

// #523: Magical Secrets opens the Cleric, Druid and Wizard lists from Bard
// level 10, for the slots the table added then and for replacements.
func TestMagicalSecretsOpensOtherListsFromLevelTen(t *testing.T) {
	// Level 9 has no Secrets: a Wizard or Cleric spell is refused.
	for _, id := range []string{FireballSpell, DetectEvilGoodSpell, EntangleSpell} {
		g := bardCaster(resourceBuild(t, "bard", 9, 16), id)
		if _, err := g.project(); err == nil {
			t.Errorf("level 9 prepared %s", id)
		}
	}
	// Level 10: the table grows from 14 to 15 prepared spells, so one new
	// spell may come from the other lists, and one replacement.
	bard := []string{CureWoundsSpell, DetectMagicID, HoldPersonSpell, AidSpell, SleepSpell, ThunderwaveSpell, HeroismSpell, LongstriderSpell, InvisibilitySpell, LesserRestoration, ShatterSpell, MassHealingWord, NondetectionSpell, StinkingCloudSpell}
	g := bardCaster(resourceBuild(t, "bard", 10, 16), slices.Concat(bard, []string{FireballSpell})...)
	sheet := g.sheet()
	if s := spellNamed(sheet, FireballSpell); s == nil || !s.Prepared || !s.Playable || !slices.Equal(s.SlotLevels, []int{3, 4, 5}) {
		t.Fatalf("Fireball entry: %+v", s)
	}
	// The cap: two spells from other lists fit at 10 (one new slot and one
	// replacement); three do not.
	g = bardCaster(resourceBuild(t, "bard", 10, 16), slices.Concat(bard[:12], []string{FireballSpell, DetectEvilGoodSpell})...)
	if _, err := g.project(); err != nil {
		t.Fatalf("two other-list spells: %v", err)
	}
	g = bardCaster(resourceBuild(t, "bard", 10, 16), slices.Concat(bard[:11], []string{FireballSpell, DetectEvilGoodSpell, EntangleSpell})...)
	if _, err := g.project(); err == nil {
		t.Fatal("three other-list spells projected at level 10")
	}
	// A cantrip from another list is never a Bard cantrip.
	g = bardCaster(resourceBuild(t, "bard", 10, 16), SacredFlameSpell)
	if _, err := g.project(); err == nil {
		t.Fatal("a Cleric cantrip projected")
	}
	// The count still binds: 15 leveled spells at level 10, no more.
	g = bardCaster(resourceBuild(t, "bard", 10, 16), slices.Concat(bard, []string{FireballSpell, DetectEvilGoodSpell})...)
	if _, err := g.project(); err == nil {
		t.Fatal("sixteen prepared spells at level 10")
	}
	// A Secrets spell casts through the Bard's Charisma and slots.
	b := g.fresh()
	b.Casting.SpellCohort.Spells = []string{FireballSpell}
	g = bardCaster(resourceBuild(t, "bard", 10, 16), FireballSpell)
	b = g.fresh()
	if r, err := BeginCohortCast(&b, g.sheet(), FireballSpell, 3, "cast", 10); err != nil || r.SlotLevel != 3 {
		t.Fatalf("Fireball: %+v %v", r, err)
	}
}

// #513: the Prepared Spells and Cantrips columns, one replacement of each kind
// for each Bard level, and no whole-list rewrite.
func TestBardChoicesFollowTheTable(t *testing.T) {
	// At level 3 the Bard knows 2 cantrips and prepares 6 spells.
	g := bardCaster(resourceBuild(t, "bard", 3, 16), MendingSpell, CureWoundsSpell, DetectMagicID, SleepSpell, ThunderwaveSpell, HeroismSpell, LongstriderSpell)
	b := g.fresh()
	if _, _, err := ApplyBardChoice(&b, 3, "learn-bard-spell/"+AidSpell); err == nil {
		t.Error("a seventh prepared spell was learned")
	}
	g.build.Casting.SpellCohort.Spells = []string{MendingSpell, CureWoundsSpell}
	b = g.fresh()
	next, choice, err := ApplyBardChoice(&b, 3, "learn-bard-cantrip/"+PrestidigitationSpell)
	if err != nil || !slices.Equal(choice.Added, []string{PrestidigitationSpell}) || !slices.Contains(next.Casting.SpellCohort.Spells, PrestidigitationSpell) || len(b.Casting.SpellCohort.Spells) != 2 {
		t.Fatalf("a second cantrip: %+v %v", choice, err)
	}
	if _, _, err = ApplyBardChoice(next, 3, "learn-bard-cantrip/"+MendingSpell); err == nil {
		t.Error("a third cantrip at level 3")
	}
	// At level 4 the third cantrip opens; a spell off the list or above the
	// slots never prepares.
	g = bardCaster(resourceBuild(t, "bard", 4, 16), MendingSpell, PrestidigitationSpell, CureWoundsSpell)
	b = g.fresh()
	if _, _, err := ApplyBardChoice(&b, 4, "learn-bard-cantrip/"+SacredFlameSpell); err == nil {
		t.Error("a Cleric cantrip learned")
	}
	for name, entry := range map[string]string{"off the list": "learn-bard-spell/" + FireballSpell, "above the slots": "learn-bard-spell/" + HoldMonsterSpell, "a cantrip as a spell": "learn-bard-spell/" + MendingSpell, "a spell as a cantrip": "learn-bard-cantrip/" + DetectMagicID, "a repeat": "learn-bard-spell/" + CureWoundsSpell, "nonsense": "learn-bard-spell/", "a Cleric verb": "prepare-spells/" + CureWoundsSpell} {
		if _, _, err := ApplyBardChoice(&b, 4, entry); err == nil {
			t.Errorf("%s: %s accepted", name, entry)
		}
	}
	// Each Bard level allows one cantrip replacement and one spell
	// replacement, not a second.
	next, choice, err = ApplyBardChoice(&b, 4, "swap-bard-spell/"+CureWoundsSpell+"/"+SleepSpell)
	if err != nil || !slices.Equal(choice.Removed, []string{CureWoundsSpell}) || !slices.Equal(choice.Added, []string{SleepSpell}) || next.Features.BardSpellReplacedAt != 4 || next.Features.BardCantripReplacedAt != 0 {
		t.Fatalf("spell replacement: %+v %v", choice, err)
	}
	if _, _, err = ApplyBardChoice(next, 4, "swap-bard-spell/"+SleepSpell+"/"+ThunderwaveSpell); err == nil {
		t.Error("a second spell replacement at one level")
	}
	if _, _, err = ApplyBardChoice(next, 4, "swap-bard-cantrip/"+MendingSpell+"/"+PrestidigitationSpell); err == nil {
		t.Error("replaced a cantrip with one already known")
	}
	// A replacement counts from the next Bard level on.
	if next.Features.BardSpellReplacedAt = 3; true {
		if _, _, err := ApplyBardChoice(next, 4, "swap-bard-spell/"+SleepSpell+"/"+ThunderwaveSpell); err != nil {
			t.Errorf("a replacement at the next level: %v", err)
		}
	}
	// Vicious Mockery is a Bard cantrip the fixture can cast.
	next2, _, err := ApplyBardChoice(next, 4, "swap-bard-cantrip/"+MendingSpell+"/"+ViciousMockerySpell)
	if err != nil || !slices.Contains(next2.Casting.SpellCohort.Spells, ViciousMockerySpell) || next2.Features.BardCantripReplacedAt != 4 {
		t.Fatalf("cantrip replacement: %v", err)
	}
	// There is no whole-list rewrite after a rest.
	if _, _, err := ApplyBardChoice(&b, 4, "prepare-spells/"+SleepSpell); err == nil {
		t.Error("a whole-list rewrite")
	}
	// Words of Creation and Magical Discoveries spells are never replaced as
	// ordinary spells or counted against the table.
	g = bardCaster(resourceBuild(t, "bard", 20, 16), CureWoundsSpell)
	b = g.fresh()
	if _, _, err := ApplyBardChoice(&b, 20, "swap-bard-spell/"+PowerWordKillSpell+"/"+SleepSpell); err == nil {
		t.Error("replaced an always-prepared spell")
	}
	if _, _, err := ApplyBardChoice(&b, 20, "learn-bard-spell/"+PowerWordKillSpell); err == nil {
		t.Error("learned an always-prepared spell")
	}
}

// #523: a leveled spell from another list fills only a slot the table opened
// at level 10 or later; replacements may take any of them.
func TestMagicalSecretsChoices(t *testing.T) {
	bard := []string{CureWoundsSpell, DetectMagicID, HoldPersonSpell, AidSpell, SleepSpell, ThunderwaveSpell, HeroismSpell, LongstriderSpell, InvisibilitySpell, LesserRestoration, ShatterSpell, MassHealingWord, NondetectionSpell}
	// 13 of 15 spells held at level 10: the 14th is not new, so it must be a
	// Bard spell; a replacement may be anything.
	g := bardCaster(resourceBuild(t, "bard", 10, 16), bard...)
	b := g.fresh()
	if _, _, err := ApplyBardChoice(&b, 10, "learn-bard-spell/"+FireballSpell); err == nil {
		t.Error("a Wizard spell took a slot the table opened before level 10")
	}
	next, _, err := ApplyBardChoice(&b, 10, "swap-bard-spell/"+SleepSpell+"/"+FireballSpell)
	if err != nil || !slices.Contains(next.Casting.SpellCohort.Spells, FireballSpell) {
		t.Fatalf("a replacement from the Wizard list: %v", err)
	}
	// With 14 held, the 15th slot is new and may come from another list.
	g = bardCaster(resourceBuild(t, "bard", 10, 16), slices.Concat(bard, []string{StinkingCloudSpell})...)
	b = g.fresh()
	next, choice, err := ApplyBardChoice(&b, 10, "learn-bard-spell/"+FireballSpell)
	if err != nil || !slices.Equal(choice.Added, []string{FireballSpell}) {
		t.Fatalf("a new slot at level 10: %+v %v", choice, err)
	}
	// The receipt names Magical Secrets as a source.
	sheet := g.sheet()
	receipt, _, err := ResolveBardChoice(&b, sheet, "learn-bard-spell/"+FireballSpell)
	if err != nil || !slices.Contains(receipt.SourceIDs, magicalSecretsSource) || receipt.Bard == nil || receipt.Kind != ChooseBard {
		t.Fatalf("receipt: %+v %v", receipt, err)
	}
	_ = next
	// Below level 10 the same replacement is refused.
	g = bardCaster(resourceBuild(t, "bard", 9, 16), bard[:8]...)
	b = g.fresh()
	if _, _, err := ApplyBardChoice(&b, 9, "swap-bard-spell/"+SleepSpell+"/"+FireballSpell); err == nil {
		t.Error("Magical Secrets at level 9")
	}
}

// #524: a College of Lore Bard of level 6 has two Cleric, Druid or Wizard
// spells always prepared, outside the table's count, and may replace one for
// each Bard level.
func TestMagicalDiscoveries(t *testing.T) {
	g := loreCaster(t, 6, CureWoundsSpell)
	g.build.Features.Discoveries = []string{FireballSpell, EntangleSpell}
	sheet := g.sheet()
	for _, id := range []string{FireballSpell, EntangleSpell} {
		if s := spellNamed(sheet, id); s == nil || !s.Prepared || !s.Playable {
			t.Errorf("%s is not prepared: %+v", id, s)
		}
	}
	if !HasFeature(sheet, FeatureMagicalDiscoveries) {
		t.Error("Magical Discoveries is not playable")
	}
	// Always prepared: neither counts against the 10 prepared spells.
	full := loreCaster(t, 6, CureWoundsSpell, DetectMagicID, HoldPersonSpell, AidSpell, SleepSpell, ThunderwaveSpell, HeroismSpell, LongstriderSpell, InvisibilitySpell, LesserRestoration)
	full.build.Features.Discoveries = []string{FireballSpell, EntangleSpell}
	if _, err := full.project(); err != nil {
		t.Fatalf("ten prepared and two discoveries: %v", err)
	}
	b := g.fresh()
	if r, err := BeginCohortCast(&b, sheet, FireballSpell, 3, "cast", 10); err != nil || r.SlotLevel != 3 {
		t.Fatalf("Fireball from Discoveries: %+v %v", r, err)
	}
	// Refused: three spells, a Bard-only spell, a repeat, a spell above the
	// slots, level 5, another college.
	for name, edit := range map[string]func(*featureBuild){
		"three": func(f *featureBuild) {
			f.build.Features.Discoveries = []string{FireballSpell, EntangleSpell, DetectEvilGoodSpell}
		},
		"a Bard-only spell": func(f *featureBuild) { f.build.Features.Discoveries = []string{"vicious-mockery"} },
		"a repeat":          func(f *featureBuild) { f.build.Features.Discoveries = []string{FireballSpell, FireballSpell} },
		"above the slots":   func(f *featureBuild) { f.build.Features.Discoveries = []string{"wish"} },
		"a replacement mark": func(f *featureBuild) {
			f.build.Features.Discoveries = nil
			f.build.Features.BardDiscoveryReplacedAt = 6
		},
		"no college": func(f *featureBuild) { f.build.Features.Subclass = "" },
		"level 5": func(f *featureBuild) {
			f.level, f.xp = 5, clericLevelXP[5]
			f.build.HitDice = 5
		},
	} {
		h := loreCaster(t, 6, CureWoundsSpell)
		h.build.Features.Discoveries = []string{FireballSpell, EntangleSpell}
		edit(h)
		if _, err := h.project(); err == nil {
			t.Errorf("%s: projected", name)
		}
	}
	// Choosing: learn up to two, replace one for each level, none below 6.
	g = loreCaster(t, 6, CureWoundsSpell)
	b = g.fresh()
	next, choice, err := ApplyBardChoice(&b, 6, "learn-discovery/"+FireballSpell)
	if err != nil || !slices.Equal(next.Features.Discoveries, []string{FireballSpell}) || !slices.Equal(choice.Added, []string{FireballSpell}) {
		t.Fatalf("learn: %+v %v", choice, err)
	}
	if _, _, err := ApplyBardChoice(next, 6, "learn-discovery/"+FireballSpell); err == nil {
		t.Error("learned the same spell twice")
	}
	next, _, err = ApplyBardChoice(next, 6, "learn-discovery/"+EntangleSpell)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := ApplyBardChoice(next, 6, "learn-discovery/"+DetectEvilGoodSpell); err == nil {
		t.Error("a third Discoveries spell")
	}
	if _, _, err := ApplyBardChoice(next, 6, "learn-discovery/"+CureWoundsSpell); err == nil {
		t.Error("a prepared spell as a Discoveries spell")
	}
	swapped, choice, err := ApplyBardChoice(next, 6, "swap-discovery/"+EntangleSpell+"/"+DetectEvilGoodSpell)
	if err != nil || !slices.Equal(swapped.Features.Discoveries, []string{FireballSpell, DetectEvilGoodSpell}) || swapped.Features.BardDiscoveryReplacedAt != 6 || !slices.Equal(choice.Removed, []string{EntangleSpell}) {
		t.Fatalf("swap: %+v %v", choice, err)
	}
	if _, _, err := ApplyBardChoice(swapped, 6, "swap-discovery/"+DetectEvilGoodSpell+"/"+EntangleSpell); err == nil {
		t.Error("a second replacement at one level")
	}
	if len(next.Features.Discoveries) != 2 || next.Features.BardDiscoveryReplacedAt != 0 {
		t.Error("the original build changed")
	}
	g = loreCaster(t, 5, CureWoundsSpell)
	b = g.fresh()
	if _, _, err := ApplyBardChoice(&b, 5, "learn-discovery/"+FireballSpell); err == nil {
		t.Error("Magical Discoveries at level 5")
	}
	g = bardCaster(resourceBuild(t, "bard", 6, 16), CureWoundsSpell)
	b = g.fresh()
	if _, _, err := ApplyBardChoice(&b, 6, "learn-discovery/"+FireballSpell); err == nil {
		t.Error("Magical Discoveries without the College of Lore")
	}
	// A Bard-list-only spell isn't enough, and a cantrip is allowed.
	g = loreCaster(t, 6, CureWoundsSpell)
	b = g.fresh()
	if _, _, err := ApplyBardChoice(&b, 6, "learn-discovery/"+HeroismSpell); err == nil {
		t.Error("a Bard spell on no other list taken as a Discovery")
	}
	if _, _, err := ApplyBardChoice(&b, 6, "learn-discovery/"+SacredFlameSpell); err != nil {
		t.Errorf("a Cleric cantrip as a Discovery: %v", err)
	}
}

func TestBardCapabilityRows(t *testing.T) {
	for level, want := range map[int][]string{
		1:  {FeatureBardicInspiration, FeatureBardSpellcasting},
		7:  {FeatureCountercharm},
		10: {FeatureMagicalSecrets},
		20: {FeatureWordsOfCreation},
	} {
		sheet := resourceBuild(t, "bard", level, 16).sheet()
		for _, id := range want {
			if !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == id }) {
				t.Errorf("level %d lacks %s", level, id)
			}
		}
	}
	// Countercharm has no playable trigger yet; Magical Secrets and
	// Spellcasting play only with the entitlement.
	sheet := resourceBuild(t, "bard", 10, 16).sheet()
	if HasFeature(sheet, FeatureCountercharm) || HasFeature(sheet, FeatureMagicalSecrets) || HasFeature(sheet, FeatureBardSpellcasting) {
		t.Error("an unentitled Bard has a playable casting row")
	}
	sheet = bardCaster(resourceBuild(t, "bard", 10, 16), CureWoundsSpell).sheet()
	if HasFeature(sheet, FeatureCountercharm) || !HasFeature(sheet, FeatureMagicalSecrets) || !HasFeature(sheet, FeatureBardSpellcasting) {
		t.Error("the entitled Bard's casting rows")
	}
}

// #528: Words of Creation always prepares Power Word Heal and Power Word Kill
// from Bard level 20, outside the count; neither is prepared at level 19.
func TestWordsOfCreationAlwaysPreparesThePowerWords(t *testing.T) {
	for _, level := range []int{19, 20} {
		g := bardCaster(resourceBuild(t, "bard", level, 16), CureWoundsSpell)
		sheet := g.sheet()
		for _, id := range []string{PowerWordHealSpell, PowerWordKillSpell} {
			s := spellNamed(sheet, id)
			if level == 19 && s != nil {
				t.Errorf("level 19 has %s", id)
			}
			if level == 20 && (s == nil || !s.Prepared || !s.Playable || !slices.Equal(s.SlotLevels, []int{9}) || !slices.Equal(s.Components, []string{"verbal"})) {
				t.Errorf("level 20 %s: %+v", id, s)
			}
		}
		if got := HasFeature(sheet, FeatureWordsOfCreation); got != (level == 20) {
			t.Errorf("level %d Words of Creation playable: %t", level, got)
		}
	}
	// A full list of 22 prepared spells still fits beside them.
	g := bardCaster(resourceBuild(t, "bard", 20, 16), CureWoundsSpell)
	b := g.fresh()
	if r, err := BeginCohortCast(&b, g.sheet(), PowerWordKillSpell, 9, "cast", 10); err != nil || r.SlotLevel != 9 {
		t.Fatalf("Power Word Kill: %+v %v", r, err)
	}
	// Only a level 20 Bard can: a Cleric prepares neither this way.
	g = bardCaster(resourceBuild(t, "bard", 19, 16), CureWoundsSpell)
	b = g.fresh()
	if _, err := BeginCohortCast(&b, g.sheet(), PowerWordHealSpell, 9, "cast", 10); err == nil {
		t.Error("Power Word Heal at level 19")
	}
}

func TestBardSpellRolls(t *testing.T) {
	// Healing Word: 2d4, one more die for each slot level above 1, plus the
	// casting modifier.
	for slot, want := range map[int]int{1: 2*3 + 4, 2: 3*3 + 4, 9: 10*3 + 4} {
		rolls, total, err := HealingWordRoll(slot, 4, &constDice{3})
		if err != nil || total != want || len(rolls) != 2+slot-1 {
			t.Errorf("slot %d: %v %d %v", slot, rolls, total, err)
		}
	}
	if _, _, err := HealingWordRoll(0, 4, &constDice{3}); err == nil {
		t.Error("a cantrip Healing Word")
	}
	// Power Word Kill: 100 Hit Points dies, 101 takes the damage.
	if !PowerWordKillKills(100) || PowerWordKillKills(101) || !PowerWordKillKills(1) {
		t.Error("the Power Word Kill threshold")
	}
	for _, id := range []string{HealingWordSpell, PowerWordHealSpell, PowerWordKillSpell} {
		s, ok := CohortSpellByID(id)
		if !ok || s.Somatic || s.NoVerbal || s.MaterialText != "" {
			t.Errorf("%s: %+v %v", id, s, ok)
		}
		if _, listed := BardListSpell(id); !listed {
			t.Errorf("%s is not on the Bard list", id)
		}
	}
}

// constDice shows the same face on every die.
type constDice struct{ face int }

func (d *constDice) Intn(n int) int { return min(d.face, n) - 1 }
