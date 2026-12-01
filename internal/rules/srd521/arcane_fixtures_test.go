package srd521

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

// wizardBook is a valid spellbook for a Wizard of level: the table's cantrips,
// a book of level 1 spells and every prepared spell from it.
func wizardBook(level int) *WizardSpellbook {
	var cantrips, firsts []string
	for _, s := range WizardSpellList() {
		switch s.Level {
		case 0:
			cantrips = append(cantrips, s.ID)
		case 1:
			firsts = append(firsts, s.ID)
		}
	}
	book := firsts[:min(len(firsts), 6+2*(level-1))]
	return &WizardSpellbook{Cantrips: cantrips[:WizardCantripCount(level)], Book: slices.Clone(book), Prepared: slices.Clone(book[:min(len(book), WizardPreparedCount(level))])}
}

func TestWizardListIsTheSeventeenAndTwoHundredPrintedEntries(t *testing.T) {
	list := WizardSpellList()
	if len(list) != 217 {
		t.Fatalf("%d entries", len(list))
	}
	perLevel := map[int]int{}
	for _, s := range list {
		perLevel[s.Level]++
	}
	if fmt.Sprint(perLevel) != "map[0:15 1:30 2:35 3:29 4:26 5:24 6:19 7:15 8:12 9:12]" {
		t.Fatalf("per level %v", perLevel)
	}
	// The embedded list is the investigation's list, entry for entry.
	raw, err := os.ReadFile("../../../docs/investigations/issue-332-wizard-spell-list.json")
	if err != nil {
		t.Fatal(err)
	}
	var source []struct {
		Name, School, Special string
		Level, Page           int
	}
	if err := json.Unmarshal(raw, &source); err != nil || len(source) != len(list) {
		t.Fatalf("%v %d", err, len(source))
	}
	names := map[string]WizardSpell{}
	for _, s := range list {
		names[s.Name] = s
	}
	for _, want := range source {
		got, ok := names[want.Name]
		if !ok || got.Level != want.Level || got.Page != want.Page || !strings.EqualFold(got.School, want.School) || got.Ritual != strings.Contains(want.Special, "R") || got.Concentration != strings.Contains(want.Special, "C") {
			t.Errorf("%s: %+v differs from %+v", want.Name, got, want)
		}
	}
	// Listed spells are members; header-only and other-class spells are not.
	for id, level := range map[string]int{"fireball": 3, "mind-spike": 2, "acid-splash": 0, "wish": 9, "detect-magic": 1} {
		if s, ok := WizardListSpell(id); !ok || s.Level != level {
			t.Errorf("%s: %+v %v", id, s, ok)
		}
	}
	for _, id := range []string{"phantasmal-force", "sorcerous-burst", "cure-wounds", "", "Fireball"} {
		if _, ok := WizardListSpell(id); ok {
			t.Errorf("%q is on the Wizard list", id)
		}
	}
}

func TestWizardCantripAndPreparedCountsFollowTheTable(t *testing.T) {
	for level := 1; level <= 20; level++ {
		want := 3
		if level >= 4 {
			want = 4
		}
		if level >= 10 {
			want = 5
		}
		if got := WizardCantripCount(level); got != want {
			t.Errorf("level %d cantrips %d, want %d", level, got, want)
		}
		sheet := resourceBuild(t, "wizard", level, 10).sheet()
		if sheet.Spellbook == nil || len(sheet.Spellbook.Cantrips) != want || sheet.Spellbook.PreparedMax != WizardPreparedCount(level) {
			t.Errorf("level %d sheet spellbook %+v", level, sheet.Spellbook)
		}
	}
	if WizardCantripCount(0) != 0 || WizardCantripCount(21) != 0 || WizardPreparedCount(0) != 0 {
		t.Error("out-of-range levels have spells")
	}
	for level, want := range map[int]int{1: 4, 5: 9, 12: 16, 16: 21, 19: 24, 20: 25} {
		if got := WizardPreparedCount(level); got != want {
			t.Errorf("prepared at %d: %d, want %d", level, got, want)
		}
	}
}

func TestWizardSpellbookIsValidated(t *testing.T) {
	cantrips := func(book *WizardSpellbook, ids ...string) { book.Cantrips = ids }
	for reason, c := range map[string]struct {
		level  int
		mutate func(*WizardSpellbook)
	}{
		"four cantrips at level one":   {1, func(b *WizardSpellbook) { b.Cantrips = append(b.Cantrips, "mage-hand") }},
		"three cantrips at level four": {4, func(b *WizardSpellbook) { b.Cantrips = b.Cantrips[:3] }},
		"four cantrips at level ten":   {10, func(b *WizardSpellbook) { b.Cantrips = b.Cantrips[:4] }},
		"a non-list cantrip":           {1, func(b *WizardSpellbook) { b.Cantrips[0] = "sacred-flame" }},
		"a Sorcerer-only cantrip":      {1, func(b *WizardSpellbook) { b.Cantrips[0] = "sorcerous-burst" }},
		"a leveled spell as cantrip":   {1, func(b *WizardSpellbook) { b.Cantrips[0] = "fireball" }},
		"a duplicate cantrip":          {1, func(b *WizardSpellbook) { b.Cantrips[1] = b.Cantrips[0] }},
		"a cantrip in the book":        {1, func(b *WizardSpellbook) { b.Book[0] = "acid-splash" }},
		"a cantrip-only book":          {1, func(b *WizardSpellbook) { b.Book, b.Prepared = []string{"acid-splash"}, nil }},
		"an empty book":                {1, func(b *WizardSpellbook) { b.Book, b.Prepared = nil, nil }},
		"a non-list book spell":        {1, func(b *WizardSpellbook) { b.Book[0] = "phantasmal-force" }},
		"a duplicate book spell":       {1, func(b *WizardSpellbook) { b.Book[1] = b.Book[0] }},
		"five prepared at level one":   {1, func(b *WizardSpellbook) { b.Prepared = b.Book[:5] }},
		"a prepared spell off book":    {1, func(b *WizardSpellbook) { b.Prepared[0] = "shield" }},
		"a duplicate prepared spell":   {1, func(b *WizardSpellbook) { b.Prepared[1] = b.Prepared[0] }},
		"a level 3 spell at level 1":   {1, func(b *WizardSpellbook) { b.Book[0], b.Prepared[0] = "fireball", "fireball" }},
		"a level 6 spell at level 9":   {9, func(b *WizardSpellbook) { b.Book[0], b.Prepared[0] = "chain-lightning", "chain-lightning" }},
		"a long appearance":            {1, func(b *WizardSpellbook) { b.Appearance = strings.Repeat("x", 61) }},
		"a control character":          {1, func(b *WizardSpellbook) { b.Material = "soft\nleather" }},
	} {
		f := resourceBuild(t, "wizard", c.level, 10)
		c.mutate(f.build.Features.Spellbook)
		if _, err := f.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
	_ = cantrips
	// A missing spellbook, or one on another class, is refused.
	f := resourceBuild(t, "wizard", 1, 10)
	f.build.Features.Spellbook = nil
	if _, err := f.project(); err == nil {
		t.Error("a Wizard without a spellbook projected")
	}
	for _, class := range []string{"sorcerer", "bard"} {
		f = resourceBuild(t, class, 5, 10)
		f.build.Features.Spellbook = wizardBook(5)
		if _, err := f.project(); err == nil {
			t.Errorf("a %s with a spellbook projected", class)
		}
	}
	// The level 3 Wizard prepares a level 2 spell; the level 5 Wizard a level 3 one.
	f = resourceBuild(t, "wizard", 5, 10)
	f.build.Features.Spellbook.Book = append(f.build.Features.Spellbook.Book, "fireball", "mind-spike")
	f.build.Features.Spellbook.Prepared = []string{"fireball", "mind-spike"}
	if _, err := f.project(); err != nil {
		t.Errorf("level 5 Wizard with Fireball: %v", err)
	}
}

func TestWizardSpellbookIdentityAndReaders(t *testing.T) {
	f := resourceBuild(t, "wizard", 3, 10)
	f.build.Features.Spellbook.Appearance, f.build.Features.Spellbook.Material = "ash-grey cover, brass clasp", "oiled leather"
	sheet := f.sheet()
	book := sheet.Spellbook
	if book.Size != "Tiny" || book.WeightLb != 3 || book.Pages != 100 || book.Appearance != "ash-grey cover, brass clasp" || book.Material != "oiled leather" {
		t.Fatalf("%+v", book)
	}
	// The pages give no spell capacity: a book of 100 spells is not invented.
	if len(book.Book) != 10 {
		t.Fatalf("book %v", book.Book)
	}
	for _, reader := range []string{SpellbookOwner, SpellbookIdentify} {
		spells, err := ReadSpellbook(sheet, reader)
		if err != nil || !slices.Equal(spells, f.build.Features.Spellbook.Book) {
			t.Errorf("%s: %v %v", reader, spells, err)
		}
	}
	for _, reader := range []string{"", "ally", "stranger", "any", "OWNER"} {
		if spells, err := ReadSpellbook(sheet, reader); err == nil || spells != nil {
			t.Errorf("reader %q read %v", reader, spells)
		}
	}
	if _, err := ReadSpellbook(resourceBuild(t, "sorcerer", 3, 10).sheet(), SpellbookOwner); err == nil {
		t.Error("a Sorcerer has a spellbook")
	}
	// Reading returns a copy.
	spells, _ := ReadSpellbook(sheet, SpellbookOwner)
	spells[0] = "changed"
	if sheet.Spellbook.Book[0] == "changed" {
		t.Error("the read shared the sheet's slice")
	}
	var forged CharacterSheet
	forged.Spellbook = book
	if _, err := ReadSpellbook(&forged, SpellbookOwner); err == nil {
		t.Error("a sheet from outside the fixture read a spellbook")
	}
}

func TestScholarGivesOneProficientSkillExpertise(t *testing.T) {
	f := resourceBuild(t, "wizard", 2, 10)
	f.build.Expertise = []string{"arcana"}
	sheet := f.sheet()
	if got := sheet.Skills["arcana"].Value; got != 0+2*sheet.Proficiency.Value {
		t.Errorf("Arcana %d with proficiency %d", got, sheet.Proficiency.Value)
	}
	if got := sheet.Skills["history"].Value; got != sheet.Proficiency.Value {
		t.Errorf("History %d is not plain proficiency", got)
	}
	for reason, c := range map[string]struct {
		class     string
		level     int
		expertise []string
	}{
		"Insight is not a Scholar skill":   {"wizard", 5, []string{"insight"}},
		"an unproficient Scholar skill":    {"wizard", 5, []string{"medicine"}},
		"two skills":                       {"wizard", 5, []string{"arcana", "history"}},
		"stacking duplicate expertise":     {"wizard", 5, []string{"arcana", "arcana"}},
		"Expertise before level two":       {"wizard", 1, []string{"arcana"}},
		"a Sorcerer has no Scholar":        {"sorcerer", 5, []string{"arcana"}},
		"an unknown skill":                 {"wizard", 5, []string{"occult"}},
		"an empty-string skill":            {"wizard", 5, []string{""}},
		"Athletics is not a Scholar skill": {"wizard", 5, []string{"athletics"}},
	} {
		g := resourceBuild(t, c.class, c.level, 10)
		g.build.Expertise = c.expertise
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
	for _, skill := range ScholarSkills {
		g := resourceBuild(t, "wizard", 2, 10)
		g.build.Skills = append(g.build.Skills, skill)
		g.build.Skills = slices.Compact(slices.Sorted(slices.Values(g.build.Skills)))
		g.build.Expertise = []string{skill}
		if _, err := g.project(); err != nil {
			t.Errorf("%s: %v", skill, err)
		}
	}
}

func capabilityIDs(sheet *CharacterSheet) []string {
	var out []string
	for _, c := range sheet.Capabilities {
		out = append(out, c.ID)
	}
	return out
}

func TestEvokerAndDraconicIdentityNeedTheirOwnClassLevel(t *testing.T) {
	for _, c := range []struct {
		class, subclass string
		level           int
		want, absent    []string
	}{
		{"wizard", Evoker, 3, []string{Evoker, "evocation-savant", "potent-cantrip"}, []string{"sculpt-spells", "empowered-evocation", "overchannel"}},
		{"wizard", Evoker, 10, []string{Evoker, "sculpt-spells", "empowered-evocation"}, []string{"overchannel"}},
		{"wizard", Evoker, 14, []string{Evoker, "overchannel"}, nil},
		{"sorcerer", DraconicSorcery, 3, []string{DraconicSorcery, "draconic-resilience", "draconic-spells"}, []string{"elemental-affinity", "dragon-wings", "dragon-companion"}},
		{"sorcerer", DraconicSorcery, 6, []string{"elemental-affinity"}, []string{"dragon-wings"}},
		{"sorcerer", DraconicSorcery, 14, []string{"dragon-wings"}, []string{"dragon-companion"}},
		{"sorcerer", DraconicSorcery, 20, []string{"dragon-wings", "dragon-companion"}, nil},
	} {
		f := resourceBuild(t, c.class, c.level, 10)
		f.build.Features.Subclass = c.subclass
		ids := capabilityIDs(f.sheet())
		for _, id := range c.want {
			if !slices.Contains(ids, id) {
				t.Errorf("%s %d lacks %s: %v", c.class, c.level, id, ids)
			}
		}
		for _, id := range c.absent {
			if slices.Contains(ids, id) {
				t.Errorf("%s %d has %s", c.class, c.level, id)
			}
		}
	}
	for reason, c := range map[string]struct {
		class, subclass string
		level           int
	}{
		"Evoker at Wizard 2":       {"wizard", Evoker, 2},
		"Draconic at Sorcerer 2":   {"sorcerer", DraconicSorcery, 2},
		"Draconic Wizard":          {"wizard", DraconicSorcery, 5},
		"Evoker Sorcerer":          {"sorcerer", Evoker, 5},
		"an unknown Sorcerer path": {"sorcerer", "wild-magic", 5},
		"an unknown Wizard school": {"wizard", "abjurer", 5},
		"Berserker Wizard":         {"wizard", Berserker, 5},
		"Lore Sorcerer":            {"sorcerer", CollegeOfLore, 5},
	} {
		f := resourceBuild(t, c.class, c.level, 10)
		f.build.Features.Subclass = c.subclass
		if _, err := f.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
}

func TestSorceryPointPoolFollowsTheTableAndRecovers(t *testing.T) {
	for level := 1; level <= 20; level++ {
		got, ok := resourceMap(resourceBuild(t, "sorcerer", level, 10).sheet())[ResourceSorceryPoints]
		want := fmt.Sprintf("%d/%d", level, level)
		if level == 1 {
			if ok {
				t.Errorf("level 1 has Sorcery Points: %s", got)
			}
			continue
		}
		if got != want {
			t.Errorf("level %d points %q, want %q", level, got, want)
		}
	}
	if SorceryPoints(0) != 0 || SorceryPoints(1) != 0 || SorceryPoints(2) != 2 || SorceryPoints(5) != 5 || SorceryPoints(21) != 0 {
		t.Error("SorceryPoints table")
	}
	// Total level does not set the cap: a Sorcerer 5 has 5 points, not 9.
	f := resourceBuild(t, "sorcerer", 5, 16)
	f.build.Features.SorceryPointsSpent = 5
	sheet, err := Project(f.stats(nil), f.level, 10, f.hp, f.xp)
	if err != nil || resourceMap(sheet)[ResourceSorceryPoints] != "0/5" {
		t.Fatalf("%v %v", err, resourceMap(sheet))
	}
	// A Short Rest recovers nothing; a Long Rest recovers all once.
	if r, err := FeatureShortRest(&f.build, sheet, "", "short", 0, nil); err != nil || len(r.Recovered) != 0 || f.build.Features.SorceryPointsSpent != 5 {
		t.Fatalf("short rest %+v %v", r, err)
	}
	r, err := FeatureLongRest(&f.build, sheet, "", "long", 0)
	if err != nil {
		t.Fatal(err)
	}
	if want := []ResourceChange{{ResourceSorceryPoints, "Sorcery Points", 0, 5}}; !slices.Equal(r.Recovered, want) || f.build.Features.SorceryPointsSpent != 0 {
		t.Fatalf("long rest %+v ledger %+v", r.Recovered, f.build.Features)
	}
	if !slices.Contains(r.SourceIDs, fontOfMagicSource) {
		t.Fatalf("sources %v", r.SourceIDs)
	}
	if again := RecoverClassResources(&f.build, sheet, r.Recharge); len(again) != 0 {
		t.Fatalf("recovered twice: %+v", again)
	}
	for reason, mutate := range map[string]func(*FeatureFixture){
		"over the cap":      func(f *FeatureFixture) { f.SorceryPointsSpent = 6 },
		"negative":          func(f *FeatureFixture) { f.SorceryPointsSpent = -1 },
		"innate over table": func(f *FeatureFixture) { f.InnateSorcerySpent = 3 },
	} {
		g := resourceBuild(t, "sorcerer", 5, 10)
		mutate(g.build.Features)
		if _, err := g.project(); err == nil {
			t.Errorf("%s projected", reason)
		}
	}
	g := resourceBuild(t, "sorcerer", 1, 10)
	g.build.Features.SorceryPointsSpent = 1
	if _, err := g.project(); err == nil {
		t.Error("a level 1 Sorcerer spent a point")
	}
	for _, class := range []string{"wizard", "bard", "fighter"} {
		g := resourceBuild(t, class, 5, 10)
		g.build.Features.SorceryPointsSpent = 1
		if _, err := g.project(); err == nil {
			t.Errorf("a %s spent a Sorcery Point", class)
		}
		g = resourceBuild(t, class, 5, 10)
		g.build.Features.InnateSorcerySpent = 1
		if _, err := g.project(); err == nil {
			t.Errorf("a %s spent Innate Sorcery", class)
		}
	}
}

func TestInnateSorceryActivation(t *testing.T) {
	f := resourceBuild(t, "sorcerer", 3, 16)
	sheet := f.sheet()
	if got := resourceMap(sheet)[FeatureInnateSorcery]; got != "2/2" {
		t.Fatalf("uses %s", got)
	}
	if reason := InnateSorceryReason(&f.build, sheet, 1000); reason != "" {
		t.Fatal(reason)
	}
	r, err := ActivateInnateSorcery(&f.build, sheet, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if r.UsesBefore != 2 || r.UsesAfter != 1 || r.StartedAt != 1000 || r.EndsAt != 1060 || r.Concentration || !slices.Equal(r.SourceIDs, []string{innateSorcerySource}) {
		t.Fatalf("%+v", r)
	}
	if f.build.Features.InnateSorcerySpent != 1 || *f.build.Features.InnateSorceryUntil != 1060 {
		t.Fatalf("%+v", f.build.Features)
	}
	// It is active for 60 seconds and ends at the 60th.
	for now, active := range map[int]bool{1000: true, 1059: true, 1060: false, 1061: false} {
		if _, got := InnateSorceryActiveUntil(&f.build, now); got != active {
			t.Errorf("at %d active %v", now, got)
		}
	}
	sheet, err = Project(f.stats(nil), f.level, 10, f.hp, f.xp)
	if err != nil || resourceMap(sheet)[FeatureInnateSorcery] != "1/2" {
		t.Fatalf("%v %v", err, resourceMap(sheet))
	}
	// Active: a second activation is refused and spends nothing.
	if _, err := ActivateInnateSorcery(&f.build, sheet, 1030); err == nil || f.build.Features.InnateSorcerySpent != 1 {
		t.Fatalf("activated while active: %v %+v", err, f.build.Features)
	}
	ApplyInnateSorcery(&f.build, sheet, 1030)
	if ids := capabilityIDs(sheet); !slices.Contains(ids, "innate-sorcery-active") {
		t.Fatalf("not listed active: %v", ids)
	}
	// After it ends the second use works; then none remain, even after expiry.
	if _, err := ActivateInnateSorcery(&f.build, sheet, 1060); err != nil {
		t.Fatal(err)
	}
	sheet, _ = Project(f.stats(nil), f.level, 10, f.hp, f.xp)
	if reason := InnateSorceryReason(&f.build, sheet, 5000); reason != "No Innate Sorcery use remains." {
		t.Fatalf("with 0 uses: %q", reason)
	}
	if _, err := ActivateInnateSorcery(&f.build, sheet, 5000); err == nil || f.build.Features.InnateSorcerySpent != 2 {
		t.Fatalf("activated with 0 uses: %v", err)
	}
	// A Short Rest regains none; a Long Rest regains both, and its receipt
	// lists them.
	if r, err := FeatureShortRest(&f.build, sheet, "", "short", 0, nil); err != nil || len(r.Recovered) != 0 {
		t.Fatalf("short rest %+v %v", r, err)
	}
	rest, err := FeatureLongRest(&f.build, sheet, "", "long", 0)
	if err != nil || len(rest.Recovered) == 0 || f.build.Features.InnateSorcerySpent != 0 {
		t.Fatalf("long rest %+v %v", rest, err)
	}
	ApplyInnateSorcery(&f.build, sheet, 9999)
	if slices.Contains(capabilityIDs(sheet), "innate-sorcery-active") {
		t.Error("an ended Innate Sorcery is listed active")
	}
	// Other classes, and a build without the fixture, cannot activate it.
	for _, class := range []string{"wizard", "bard", "fighter"} {
		g := resourceBuild(t, class, 5, 10)
		if reason := InnateSorceryReason(&g.build, g.sheet(), 0); reason == "" {
			t.Errorf("a %s can activate Innate Sorcery", class)
		}
	}
	if InnateSorceryReason(nil, sheet, 0) == "" || InnateSorceryReason(&Build{Class: "sorcerer"}, sheet, 0) == "" {
		t.Error("activated without a fixture")
	}
	// A foreign end second on another class is not a Sorcerer's state.
	g := resourceBuild(t, "wizard", 5, 10)
	until := 100
	g.build.Features.InnateSorceryUntil = &until
	if _, err := g.project(); err == nil {
		t.Error("a Wizard saved an Innate Sorcery end")
	}
}

func TestClassFeatureSourcePredicatesRunOnOwnClassLevel(t *testing.T) {
	catalogue, err := DecodeCharacterCatalogue(strings.NewReader(string(draconicCatalogueJSON)))
	if err != nil {
		t.Fatal(err)
	}
	var identity CharacterRequirement
	for _, r := range catalogue.Records {
		if r.Requirement != nil && strings.HasSuffix(r.ID, "draconic-sorcery/identity-level") {
			identity = *r.Requirement
		}
	}
	for level, want := range map[int]bool{1: false, 2: false, 3: true, 7: true, 20: true} {
		got, err := ExecuteRequirement(&identity, ClassStanding{Class: "sorcerer", Level: level})
		if err != nil || got != want {
			t.Errorf("Sorcerer %d: %v %v", level, got, err)
		}
	}
	// Total level is not the class level: a Sorcerer 1 with total 7 and a
	// Sorcerer 3 with total 7 differ only in their Sorcerer level.
	if ok, _ := ExecuteRequirement(&identity, ClassStanding{Class: "sorcerer", Level: 1}); ok {
		t.Error("total level reached the grant")
	}
	for reason, c := range map[string]struct {
		req      CharacterRequirement
		standing ClassStanding
	}{
		"unknown key":      {CharacterRequirement{Key: "srd-5.2.1:mechanic/sorcerer/draconic-sorcery/unknown", RecordRefs: identity.RecordRefs, Parameters: identity.Parameters}, ClassStanding{"sorcerer", 3}},
		"another class":    {identity, ClassStanding{"wizard", 3}},
		"unknown class":    {identity, ClassStanding{"artificer", 3}},
		"unknown record":   {CharacterRequirement{Key: identity.Key, RecordRefs: []string{"srd-5.2.1:character/class/artificer"}, Parameters: identity.Parameters}, ClassStanding{"sorcerer", 3}},
		"extra record":     {CharacterRequirement{Key: identity.Key, RecordRefs: append(slices.Clone(identity.RecordRefs), "srd-5.2.1:character/class/wizard"), Parameters: identity.Parameters}, ClassStanding{"sorcerer", 3}},
		"zero minimum":     {CharacterRequirement{Key: identity.Key, RecordRefs: identity.RecordRefs, Parameters: map[string]int{"minimum-level": 0}}, ClassStanding{"sorcerer", 3}},
		"minimum over 20":  {CharacterRequirement{Key: identity.Key, RecordRefs: identity.RecordRefs, Parameters: map[string]int{"minimum-level": 21}}, ClassStanding{"sorcerer", 3}},
		"extra parameter":  {CharacterRequirement{Key: identity.Key, RecordRefs: identity.RecordRefs, Parameters: map[string]int{"minimum-level": 3, "extra": 1}}, ClassStanding{"sorcerer", 3}},
		"no parameter":     {CharacterRequirement{Key: identity.Key, RecordRefs: identity.RecordRefs, Parameters: map[string]int{}}, ClassStanding{"sorcerer", 3}},
		"level zero":       {identity, ClassStanding{"sorcerer", 0}},
		"level twenty-one": {identity, ClassStanding{"sorcerer", 21}},
		"a bare key":       {CharacterRequirement{Key: "class-level", RecordRefs: identity.RecordRefs, Parameters: identity.Parameters}, ClassStanding{"sorcerer", 3}},
	} {
		if ok, err := ExecuteRequirement(&c.req, c.standing); err == nil || ok {
			t.Errorf("%s: %v %v", reason, ok, err)
		}
	}
	if ok, err := ExecuteRequirement(nil, ClassStanding{"sorcerer", 3}); err == nil || ok {
		t.Error("a nil requirement passed")
	}
	// A boolean or decimal level cannot be decoded at all.
	for _, bad := range []string{"true", "3.5", `"3"`, "null"} {
		raw := strings.Replace(string(draconicCatalogueJSON), `"minimum-level": 3`, `"minimum-level": `+bad, 1)
		if bad == "null" {
			continue
		}
		if _, err := DecodeCharacterCatalogue(strings.NewReader(raw)); err == nil {
			t.Errorf("minimum-level %s decoded", bad)
		}
	}
}

func TestDraconicGrantsComeFromThePredicatesAndMatchTheSubclassTable(t *testing.T) {
	table, _ := classSubclass("sorcerer")
	for level := 1; level <= 20; level++ {
		got, err := DraconicGrants(ClassStanding{"sorcerer", level}, DraconicSorcery)
		if err != nil {
			t.Fatal(err)
		}
		want := table.FeaturesAt(level)
		if level < 3 {
			want = nil
		}
		if len(got) != len(want) {
			t.Fatalf("level %d: %v, want %v", level, got, want)
		}
		for i := range got {
			if got[i].ID != want[i].ID || got[i].Name != want[i].Name || got[i].Level != want[i].Level {
				t.Errorf("level %d feature %d: %+v, want %+v", level, i, got[i], want[i])
			}
		}
	}
	for reason, c := range map[string]struct {
		standing ClassStanding
		subclass string
	}{
		"another subclass": {ClassStanding{"sorcerer", 20}, "wild-magic"},
		"a Wizard":         {ClassStanding{"wizard", 20}, DraconicSorcery},
		"no subclass":      {ClassStanding{"sorcerer", 20}, ""},
	} {
		if got, err := DraconicGrants(c.standing, c.subclass); err != nil || got != nil {
			t.Errorf("%s: %v %v", reason, got, err)
		}
	}
	if _, err := DraconicGrants(ClassStanding{"sorcerer", 21}, DraconicSorcery); err == nil {
		t.Error("level 21 reached the grants")
	}
	// An admitted fixture has a standing; a forged or foreign sheet has none.
	f := resourceBuild(t, "sorcerer", 3, 10)
	standing, err := StandingOf(f.sheet(), &f.build)
	if err != nil || standing != (ClassStanding{"sorcerer", 3}) {
		t.Fatalf("%+v %v", standing, err)
	}
	forged := *f.build.Features
	forged.Entitled = false
	for reason, c := range map[string]struct {
		sheet *CharacterSheet
		build *Build
	}{
		"no sheet":           {nil, &f.build},
		"no build":           {f.sheet(), nil},
		"forged entitlement": {f.sheet(), &Build{Class: "sorcerer", Features: &forged}},
		"another profile":    {f.sheet(), &Build{Class: "sorcerer", Features: &FeatureFixture{Profile: "imported", Entitled: true}}},
		"a foreign sheet":    {&CharacterSheet{Scope: "sorcerer-3"}, &f.build},
	} {
		if _, err := StandingOf(c.sheet, c.build); err == nil {
			t.Errorf("%s had a standing", reason)
		}
	}
}

func TestSorcererAndWizardJSONRoundTrip(t *testing.T) {
	f := resourceBuild(t, "wizard", 1, 10)
	raw, err := json.Marshal(f.build.Features)
	if err != nil {
		t.Fatal(err)
	}
	var back FeatureFixture
	if err := json.Unmarshal(raw, &back); err != nil || !slices.Equal(back.Spellbook.Book, f.build.Features.Spellbook.Book) {
		t.Fatalf("%s %v", raw, err)
	}
	clone := f.build.Features.clone()
	clone.Spellbook.Book[0] = "changed"
	if f.build.Features.Spellbook.Book[0] == "changed" {
		t.Error("clone shares the spellbook")
	}
	until := 10
	s := resourceBuild(t, "sorcerer", 3, 10)
	s.build.Features.InnateSorceryUntil = &until
	c := s.build.Features.clone()
	*c.InnateSorceryUntil = 99
	if until != 10 {
		t.Error("clone shares the end second")
	}
	raw, _ = json.Marshal(resourceBuild(t, "sorcerer", 3, 10).build.Features)
	if string(raw) != `{"profile":"class-features-isolated-v1","isolated_entitlement":true,"armor_class":14}` {
		t.Fatalf("%s", raw)
	}
}
