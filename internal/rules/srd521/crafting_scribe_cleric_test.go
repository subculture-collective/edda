package srd521

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
)

func scribeWorker(sheet *CharacterSheet, b *Build, level int, tool string, arcana bool) CraftWorker {
	w := craftWorker("a", tool)
	w.Arcana, w.ClericScribe = arcana, ClericScribing(b, sheet, level)
	return w
}

// #2117: the ten printed rows, and nothing outside them.
func TestSpellScrollCosts(t *testing.T) {
	want := []struct {
		days int
		gp   int64
	}{{1, 15}, {1, 25}, {3, 100}, {5, 150}, {10, 1_000}, {25, 1_500}, {40, 10_000}, {50, 12_500}, {60, 15_000}, {120, 50_000}}
	for level, w := range want {
		if row, ok := ScribingRowFor(level); !ok || row.Days != w.days || row.CostCP != w.gp*GoldValueCP {
			t.Errorf("level %d: %+v", level, row)
		}
	}
	for _, level := range []int{-1, 10} {
		if _, ok := ScribingRowFor(level); ok {
			t.Errorf("level %d has a row", level)
		}
	}
}

// #2117: a level 5 Cleric with Wisdom 16 saves DC 14 and +6, and only for the
// spells it has prepared.
func TestClericScribingValues(t *testing.T) {
	f := lifeCleric(t, 5, SacredFlameSpell, SanctuarySpell, RevivifySpell)
	sheet := f.sheet()
	got := ClericScribing(&f.build, sheet, 5)
	if got.Unavailable != "" || len(got.Spells) != 3 {
		t.Fatalf("%+v", got)
	}
	for _, spell := range []string{SacredFlameSpell, SanctuarySpell, RevivifySpell} {
		if want := (ScribeValues{Spell: spell, Class: "cleric", Level: 5, SaveDC: 14, AttackBonus: 6}); got.Spells[spell] != want || !want.fits(spell) {
			t.Errorf("%s: %+v", spell, got.Spells[spell])
		}
	}
	unprepared := lifeCleric(t, 5, SacredFlameSpell, SanctuarySpell)
	// A Life Domain Cleric always has Revivify prepared from level 5.
	if _, ok := ClericScribing(&unprepared.build, unprepared.sheet(), 5).Spells[RevivifySpell]; !ok {
		t.Error("the Life Domain's Revivify is missing")
	}
	unprepared.build.Features.Subclass = ""
	if _, ok := ClericScribing(&unprepared.build, sheet, 5).Spells[RevivifySpell]; ok {
		t.Error("an unprepared Revivify can be scribed")
	}
	f.build.Casting.SpellCohort.Entitled = false
	if got := ClericScribing(&f.build, sheet, 5); len(got.Spells) != 0 {
		t.Errorf("no entitlement: %+v", got)
	}
	// A created Cleric's own cantrips count by name.
	created := Build{Class: "cleric", Casting: &CastingBuild{Choices: &CasterChoices{Cantrips: []string{"Sacred Flame"}, PreparedSpells: []string{"Bless"}}}}
	if got := ClericScribing(&created, sheet, 1); len(got.Spells) != 1 || got.Spells[SacredFlameSpell].Level != 1 {
		t.Errorf("created Cleric: %+v", got)
	}
	multi := f.build
	multi.Multiclass = &MulticlassFixture{}
	for name, tc := range map[string]struct {
		b    *Build
		s    *CharacterSheet
		want string
	}{
		"nothing":     {nil, nil, "cannot be read"},
		"multiclass":  {&multi, sheet, "multiclass scribe belongs to the scribing coverage spike"},
		"other class": {&Build{Class: "wizard"}, sheet, "Other classes belong to the scribing coverage spike"},
	} {
		if got := ClericScribing(tc.b, tc.s, 5); !strings.Contains(got.Unavailable, tc.want) || len(got.Spells) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// #2117: each accepted scroll has its printed row, and every refusal stands on
// its own.
func TestClericScribingProjects(t *testing.T) {
	f := lifeCleric(t, 5, SacredFlameSpell, SanctuarySpell, RevivifySpell)
	sheet, supplies := f.sheet(), []string{CalligraphersSuppliesIdentity}
	assigned := map[string]CraftRulingValue{RulingAssignedTool: {Tool: CalligraphersSuppliesIdentity}}
	arcana := scribeWorker(sheet, &f.build, 5, "Smith's Tools", true)
	scribe := scribeWorker(sheet, &f.build, 5, "Calligrapher's Supplies", false)
	product := func(id string) string {
		i := slices.IndexFunc(scribableSpells, func(s ScribableSpell) bool { return s.Spell == id })
		return scribableSpells[i].Product()
	}
	for name, tc := range map[string]struct {
		spell   string
		worker  CraftWorker
		owned   []string
		rulings map[string]CraftRulingValue
		days    int
		gp      int64
		rarity  string
		used    []string
	}{
		"Sanctuary by Arcana":          {SanctuarySpell, arcana, nil, nil, 1, 25, "common", nil},
		"Sacred Flame by supplies":     {SacredFlameSpell, scribe, supplies, nil, 1, 15, "common", nil},
		"Sacred Flame by ruling":       {SacredFlameSpell, scribe, nil, assigned, 1, 15, "common", []string{RulingAssignedTool}},
		"a ruling nobody needed":       {SacredFlameSpell, scribe, supplies, assigned, 1, 15, "common", nil},
		"a ruling Arcana doesn't need": {RevivifySpell, arcana, nil, assigned, 5, 150, "uncommon", nil},
	} {
		d, reason := describeCraft(t, product(tc.spell), []CraftWorker{tc.worker}, tc.owned, tc.rulings)
		if reason != "" || d.Days != tc.days || d.CostCP != tc.gp*GoldValueCP || d.Tool != "" || d.Product.Rarity != tc.rarity || d.Product.Slug != SpellScrollID || d.Product.ItemType != "consumable" ||
			!slices.Equal(d.Rulings, tc.used) || !slices.Contains(d.SourceIDs, ScrollScribingSourceID) || !slices.Contains(d.SourceIDs, SourceID(tc.spell)) {
			t.Errorf("%s: %+v %q", name, d, reason)
		}
	}

	unprepared, multi, other := arcana, arcana, arcana
	unprepared.ClericScribe = ClericScribe{Spells: maps.Clone(arcana.ClericScribe.Spells)}
	delete(unprepared.ClericScribe.Spells, SanctuarySpell)
	multi.ClericScribe = ClericScribe{Unavailable: "A multiclass scribe belongs to " + scribingSpike + "."}
	other.ClericScribe = ClericScribing(&Build{Class: "wizard"}, sheet, 5)
	neither := scribeWorker(sheet, &f.build, 5, "Smith's Tools", false)
	helper := arcana
	helper.ID, helper.Name = "b", "B"
	for name, tc := range map[string]struct {
		product string
		workers []CraftWorker
		owned   []string
		want    string
	}{
		"neither proficiency":  {product(SanctuarySpell), []CraftWorker{neither}, supplies, "no recorded proficiency in Arcana or with Calligrapher’s Supplies"},
		"supplies not carried": {product(SanctuarySpell), []CraftWorker{scribe}, nil, "does not carry Calligrapher’s Supplies"},
		"not prepared":         {product(SanctuarySpell), []CraftWorker{unprepared}, nil, "does not have Sanctuary prepared"},
		"other class":          {product(SanctuarySpell), []CraftWorker{other}, nil, "Other classes belong to the scribing coverage spike"},
		"multiclass":           {product(SanctuarySpell), []CraftWorker{multi}, nil, "multiclass scribe belongs to the scribing coverage spike"},
		"assistant":            {product(SanctuarySpell), []CraftWorker{arcana, helper}, nil, "takes no assistant"},
		"higher level":         {ScrollVariant(2) + scribedSpellPart + SanctuarySpell, []CraftWorker{arcana}, nil, "at its own level, 1"},
		"another level 2":      {ScrollVariant(2) + scribedSpellPart + AidSpell, []CraftWorker{arcana}, nil, "the scribing coverage spike (#2122)"},
		"a level 4 scroll":     {ScrollVariant(4), []CraftWorker{arcana}, nil, "the scribing coverage spike (#2122)"},
		"unknown spell":        {ScrollVariant(1) + scribedSpellPart + "sanctuary-of-doom", []CraftWorker{arcana}, nil, "No SRD 5.2.1 spell list names that spell"},
		"no such level":        {spellScrollVariant + "level-10", []CraftWorker{arcana}, nil, "a cantrip or a spell of level 1 to 9"},
	} {
		if _, reason := describeCraft(t, tc.product, tc.workers, tc.owned, nil); !strings.Contains(reason, tc.want) {
			t.Errorf("%s: want %q, got %q", name, tc.want, reason)
		}
	}
}

// #2117: a saved project that is not exactly the printed one opens nothing.
func TestSavedScribingDescriptorIsExact(t *testing.T) {
	s := scribableSpells[2]
	if d := s.descriptor("a"); d.Validate(CraftProcedures()) != nil || d.Days != 5 || d.CostCP != 150*GoldValueCP {
		t.Fatalf("%+v %v", d, d.Validate(CraftProcedures()))
	}
	for name, edit := range map[string]func(*CraftDescriptor){
		"cost":        func(d *CraftDescriptor) { d.CostCP-- },
		"days":        func(d *CraftDescriptor) { d.Days = 1 },
		"product":     func(d *CraftDescriptor) { d.Product.Identity = scribableSpells[1].Product() },
		"rarity":      func(d *CraftDescriptor) { d.Product.Rarity = "rare" },
		"slug":        func(d *CraftDescriptor) { d.Product.Slug = "" },
		"assistant":   func(d *CraftDescriptor) { d.Participants = append(d.Participants, "b") },
		"source":      func(d *CraftDescriptor) { d.SourceIDs = d.SourceIDs[:2] },
		"workday":     func(d *CraftDescriptor) { d.Rulings = []string{RulingWorkdayWithoutComponents} },
		"two rulings": func(d *CraftDescriptor) { d.Rulings = []string{RulingAssignedTool, RulingAssignedTool} },
	} {
		d := s.descriptor("a")
		edit(&d)
		if d.Validate(CraftProcedures()) == nil {
			t.Errorf("a changed %s passed", name)
		}
	}
}

// #2118: a scribed scroll keeps its scribe's values; a found one keeps the
// printed table. Neither takes the reader's.
func TestScribedScrollValues(t *testing.T) {
	const saved = `{"spell":"sacred-flame","class":"cleric","character_level":5,"save_dc":14,"attack_bonus":6}`
	record := func(spell string, level int, scribe string) ItemRecord {
		t.Helper()
		raw := fmt.Sprintf(`{"srd521_id":"spell-scroll","srd521_scroll":{"spell":%q,"level":%d}`, spell, level)
		if scribe != "" {
			raw += `,"srd521_scroll_scribe":` + scribe
		}
		r, ok := DecodeItemRecord("scroll", []byte(raw+"}"), true, false)
		if !ok {
			t.Fatal(raw)
		}
		return r
	}
	scribed := record(SacredFlameSpell, 0, saved)
	if scribed.Scroll == nil || scribed.Scribe == nil || *scribed.Scribe != (ScribeValues{Spell: SacredFlameSpell, Class: "cleric", Level: 5, SaveDC: 14, AttackBonus: 6}) {
		t.Fatalf("%+v", scribed)
	}
	if found := record(SacredFlameSpell, 0, ""); found.Scroll == nil || found.Scribe != nil {
		t.Fatalf("%+v", found)
	}
	// Values that can't be the scribe's leave the scroll unreadable, and never
	// fall back to the printed table.
	for name, r := range map[string]ItemRecord{
		"null":           record(SacredFlameSpell, 0, "null"),
		"empty":          record(SacredFlameSpell, 0, "{}"),
		"wrong type":     record(SacredFlameSpell, 0, `"14"`),
		"another spell":  record(SanctuarySpell, 1, saved),
		"no class":       record(SacredFlameSpell, 0, strings.Replace(saved, `"cleric"`, `""`, 1)),
		"level 0":        record(SacredFlameSpell, 0, strings.Replace(saved, `level":5`, `level":0`, 1)),
		"level 21":       record(SacredFlameSpell, 0, strings.Replace(saved, `level":5`, `level":21`, 1)),
		"split values":   record(SacredFlameSpell, 0, strings.Replace(saved, `dc":14`, `dc":15`, 1)),
		"a huge bonus":   record(SacredFlameSpell, 0, strings.Replace(strings.Replace(saved, `dc":14`, `dc":28`, 1), `bonus":6`, `bonus":20`, 1)),
		"a string value": record(SacredFlameSpell, 0, strings.Replace(saved, `dc":14`, `dc":"14"`, 1)),
	} {
		if r.Scroll != nil || r.Scribe != nil {
			t.Errorf("%s: %+v", name, r)
		}
	}

	reader := thiefBuild(t, 13).sheet()
	own, found := scrollOf(SacredFlameSpell, 0), scrollOf(SacredFlameSpell, 0)
	own.Scribe = scribed.Scribe
	r, err := UseScroll(reader, own, &zeroFaces{})
	if err != nil || !r.Cast || !r.Scribed || r.SaveDC != 14 || r.AttackBonus != 6 || !slices.Contains(r.SourceIDs, ScrollScribingSourceID) {
		t.Errorf("scribed: %v %+v", err, r)
	}
	p, err := UseScroll(reader, found, &zeroFaces{})
	if err != nil || p.Scribed || p.SaveDC != 13 || p.AttackBonus != 5 || slices.Contains(p.SourceIDs, ScrollScribingSourceID) {
		t.Errorf("found: %v %+v", err, p)
	}
	if own.CantripLevel(1) != 5 || own.CantripLevel(17) != 5 || found.CantripLevel(1) != 1 || found.CantripLevel(17) != 17 {
		t.Error("a scribed cantrip works at its scribe's level, a found one at its reader's")
	}
	// The check to read a higher scroll is 10 plus the spell level, whatever
	// the scribe saved.
	high := scrollOf(AidSpell, 2)
	high.Scribe = &ScribeValues{Spell: AidSpell, Class: "cleric", Level: 20, SaveDC: 21, AttackBonus: 13}
	for face, cast := range map[int]bool{11: false, 12: true} {
		if r, err := UseScroll(reader, high, &zeroFaces{face}); err != nil || r.CheckDC != 12 || r.Cast != cast || r.SaveDC != 21 {
			t.Errorf("check with %d: %v %+v", face, err, r)
		}
	}
	// Values handed in for another spell read nothing.
	mismatched := own
	mismatched.Spell = "light"
	if ScrollReason(reader, mismatched) == "" {
		t.Error("another spell's values were accepted")
	}
}
