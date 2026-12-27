package srd521

import (
	"slices"
	"strings"
	"testing"
)

func druidBuild(t *testing.T, level int, forms ...string) *featureBuild {
	t.Helper()
	f := resourceBuild(t, "druid", level, 10)
	f.build.Features.KnownForms = forms
	return f
}

func TestWildShapeKnownFormsFollowTheBeastShapesTable(t *testing.T) {
	for _, want := range []struct {
		level, forms int
		rating       string
	}{{1, 0, "0"}, {2, 4, "1/4"}, {3, 4, "1/4"}, {4, 6, "1/2"}, {7, 6, "1/2"}, {8, 8, "1"}, {20, 8, "1"}} {
		forms, rating, fly := WildShapeLimits(want.level)
		if forms != want.forms || rating != want.rating || fly != (want.level >= 8) {
			t.Errorf("level %d: %d forms, %s, fly %t", want.level, forms, rating, fly)
		}
	}
	// A Druid with no known form keeps the capacity-only row.
	sheet := resourceBuild(t, "druid", 2, 10).sheet()
	if HasFeature(sheet, FeatureWildShape) {
		t.Fatal("Wild Shape is playable without a known form")
	}
	sheet = druidBuild(t, 2, "wolf", RidingHorseForm).sheet()
	if !HasFeature(sheet, FeatureWildShape) || !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "wild-shape-form:wolf" && c.Playable }) {
		t.Fatalf("capabilities: %+v", sheet.Capabilities)
	}
	if !HasFeature(druidBuild(t, 8, "brown-bear").sheet(), FeatureWildShape) {
		t.Fatal("a level 8 Druid knows a Brown Bear")
	}
	for name, f := range map[string]*featureBuild{
		"a Brown Bear before level 8": druidBuild(t, 4, "brown-bear"),
		"a creature that is no Beast": druidBuild(t, 8, "giant-eagle"),
		"an Owl before level 8":       druidBuild(t, 7, "owl"),
		"a Polar Bear at any level":   druidBuild(t, 20, "polar-bear"),
		"a duplicate form":            druidBuild(t, 2, "wolf", "wolf"),
		"another class": func() *featureBuild {
			f := resourceBuild(t, "cleric", 2, 10)
			f.build.Features.KnownForms = []string{"wolf"}
			return f
		}(),
		"a level 1 Druid": druidBuild(t, 1, "wolf"),
	} {
		if _, err := f.project(); err == nil {
			t.Errorf("%s projected", name)
		}
	}
	// A saved form must be a known one with a duration and an equipment choice.
	f := druidBuild(t, 2, "wolf")
	f.build.Features.WildShape = &WildShapeState{Form: RidingHorseForm, Revision: beastRevision(t, RidingHorseForm), StartedAt: 0, Until: 3600, Equipment: EquipmentMerge}
	if _, err := f.project(); err == nil {
		t.Fatal("an unknown saved form projected")
	}
	f.build.Features.WildShape = &WildShapeState{Form: "wolf", Revision: beastRevision(t, "wolf"), StartedAt: 0, Until: 3600, Equipment: "wear"}
	if _, err := f.project(); err == nil {
		t.Fatal("worn equipment projected")
	}
}

func beastRevision(t *testing.T, form string) string {
	t.Helper()
	beast, err := BeastFormRecord(form)
	if err != nil {
		t.Fatal(err)
	}
	return beast.Revision
}

// The sheet offers every eligible Beast that the Druid doesn't know yet, and each of them
// can be known and taken.
func TestWildShapeOffersEveryEligibleBeast(t *testing.T) {
	for _, tc := range []struct {
		level      int
		has, lacks []string
	}{
		{2, []string{"rat", "riding-horse", "spider", "cat", "giant-badger"}, []string{"wolf", "ape", "owl", "brown-bear"}},
		{4, []string{"ape", "black-bear", "crocodile", "giant-wasp"}, []string{"wolf", "giant-owl", "brown-bear"}},
		{8, []string{"brown-bear", "dire-wolf", "giant-spider", "owl", "giant-wasp", "octopus"}, []string{"wolf", "polar-bear"}},
	} {
		options := druidBuild(t, tc.level, "wolf").sheet().WildShapeOptions
		has := func(id string) bool {
			return slices.ContainsFunc(options, func(o SpellChoice) bool { return o.ID == id })
		}
		for _, id := range tc.has {
			if beast, err := BeastFormRecord(id); err != nil || has(id) != (tc.level >= 8 || beast.Monster.Speeds["fly"] == 0) {
				t.Errorf("level %d: %s offered: %t, %v", tc.level, id, has(id), err)
			}
		}
		if i := slices.IndexFunc(tc.lacks, has); i >= 0 {
			t.Errorf("level %d offers %s", tc.level, tc.lacks[i])
		}
		for _, o := range options {
			beast, err := BeastFormRecord(o.ID)
			if err != nil {
				t.Fatal(err)
			}
			m := beast.Monster
			f := druidBuild(t, tc.level, o.ID)
			if _, _, _, err := AssumeWildShape(&f.build, f.sheet(), nil, o.ID, 100); err != nil {
				t.Errorf("%s: %v", o.ID, err)
				continue
			}
			sheet := f.sheet()
			if o.Label != m.Name+" (CR "+m.CR+")" || sheet.Defenses["armor-class"].Value != m.AC || sheet.WalkingSpeed() != m.Speeds["walk"] || sheet.FlySpeed != m.Speeds["fly"] || sheet.ClimbSpeed != m.Speeds["climb"] || sheet.SwimSpeed != m.Speeds["swim"] || sheet.Size != m.Sizes[0] || sheet.HP.Value != f.hp {
				t.Errorf("%s: %+v", o.ID, sheet)
			}
			for _, a := range beast.Actions() {
				if !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == FormAttackPrefix+a.ID && c.Playable }) {
					t.Errorf("%s has no %s", o.ID, a.Name)
				}
			}
		}
		t.Logf("level %d: %d forms besides the Wolf", tc.level, len(options))
	}
}

// A form brings its senses and Resistances, and a Druid's own features stay.
func TestWildShapeGivesTheBodyOfTheBeast(t *testing.T) {
	for form, want := range map[string]struct {
		sense      string
		feet       int
		resistance string
	}{
		"bat":               {BlindsightSense, 60, ""},
		"giant-badger":      {"darkvision", 60, "poison"},
		"giant-spider":      {"darkvision", 60, ""},
		"giant-fire-beetle": {BlindsightSense, 30, "fire"},
	} {
		f := druidBuild(t, 8, form)
		if _, _, _, err := AssumeWildShape(&f.build, f.sheet(), nil, form, 100); err != nil {
			t.Fatalf("%s: %v", form, err)
		}
		sheet := f.sheet()
		if !slices.ContainsFunc(sheet.Senses, func(s SheetSense) bool { return s.ID == want.sense && s.Feet == want.feet }) {
			t.Errorf("%s: senses %+v", form, sheet.Senses)
		}
		if got := slices.ContainsFunc(sheet.Resistances, func(r ResistanceSource) bool { return r.DamageType == want.resistance }); got != (want.resistance != "") {
			t.Errorf("%s: resistances %+v", form, sheet.Resistances)
		}
		if !HasFeature(sheet, FeatureWildShape) {
			t.Errorf("%s lost the Druid's features", form)
		}
	}
}

func TestWildShapeAssumeReplaceAndLeave(t *testing.T) {
	f := druidBuild(t, 5, "wolf", RidingHorseForm)
	sheet := f.sheet()
	pool, offer, r, err := AssumeWildShape(&f.build, sheet, nil, "wolf", 100)
	if err != nil {
		t.Fatal(err)
	}
	// Level 5: 2 hours, 5 Temporary Hit Points, one of two uses spent.
	if r.Mode != "assume" || r.EndsAt != 100+2*3600 || r.UsesBefore != 2 || r.UsesAfter != 1 || r.ArmorClass != 12 || r.SpeedFeet != 40 || r.Equipment != EquipmentMerge || offer != nil || pool == nil || pool.Amount != 5 || pool.Source != wildShapeSource {
		t.Fatalf("assume: %+v pool %+v offer %+v", r, pool, offer)
	}
	if f.build.Features.WildShapeSpent != 1 || ActiveWildShape(&f.build, 100) == nil || ActiveWildShape(&f.build, 100+2*3600) != nil {
		t.Fatalf("saved: %+v", f.build.Features)
	}
	// The form's Armor Class, Speed and attack replace the Druid's.
	sheet = f.sheet()
	ShowWildShapeTime(sheet, &f.build, 100+3600)
	if active, _ := capability(sheet, wildShapeActive); !strings.Contains(active.Label, "you are a Wolf") || !strings.HasSuffix(active.Label, "; 1 hour left") {
		t.Fatalf("active: %q", active.Label)
	}
	if sheet.Defenses["armor-class"].Value != 12 || sheet.WalkingSpeed() != 40 || !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == "form-attack:bite" }) || sheet.HP.Value != f.hp {
		t.Fatalf("shaped sheet: %+v %+v", sheet.Defenses, sheet.Capabilities)
	}
	if shape := WornShape(&f.build, 200); !shape.WildShaped() || shape.Label() != "Wild Shape" || shape.Source() != wildShapeSource || ShapeForm(&f.build, 200).Slug != "wolf" || WornShape(&f.build, 100+2*3600) != nil {
		t.Fatalf("shape: %+v", shape)
	}
	// Wild Shape again takes the same form anew.
	sheet = f.sheet()
	if reason := WildShapeReason(&f.build, sheet, "wolf", 200); reason != "" {
		t.Fatalf("same form: %q", reason)
	}
	// A second use replaces the form; the held pool waits for a choice.
	// Worn armor and a Shield that fall leave the build.
	f.build.Armor, f.build.Shield = "leather-armor", true
	_, offer, r, err = AssumeWildShape(&f.build, sheet, pool, RidingHorseForm+":fall", 200)
	if f.build.Armor != "none" || f.build.Shield {
		t.Fatalf("fallen equipment stayed worn: %q %v", f.build.Armor, f.build.Shield)
	}
	if err != nil || r.Mode != "replace" || r.PriorForm != "wolf" || r.Equipment != EquipmentFall || offer == nil || offer.Amount != 5 || r.TempHP.Kept != KeptPending {
		t.Fatalf("replace: %+v offer %+v %v", r, offer, err)
	}
	sheet = f.sheet()
	if reason := WildShapeReason(&f.build, sheet, "wolf", 300); reason != "No Wild Shape use remains." {
		t.Fatalf("no use: %q", reason)
	}
	left, err := LeaveWildShape(&f.build, 300)
	if err != nil || left.Mode != "end" || left.FormName != "Riding Horse" || f.build.Features.WildShape != nil || f.build.Features.WildShapeSpent != 2 {
		t.Fatalf("leave: %+v %v", left, err)
	}
	if _, err := LeaveWildShape(&f.build, 300); err == nil {
		t.Fatal("left twice")
	}
	if own := f.sheet(); own.Defenses["armor-class"].Value == 12 || slices.ContainsFunc(own.Capabilities, func(c Capability) bool { return strings.HasPrefix(c.ID, FormAttackPrefix) }) {
		t.Fatalf("still in the form: %+v", own.Defenses)
	}
}

func TestWildShapeRefusals(t *testing.T) {
	f := druidBuild(t, 2, "wolf")
	sheet := f.sheet()
	for entry, want := range map[string]string{
		"riding-horse":   "don't know",
		"giant-eagle":    "known Beast forms",
		"wolf:wear":      "GM's ruling",
		"wolf:merge":     "known Beast forms",
		"wolf:somewhere": "known Beast forms",
	} {
		if reason := WildShapeReason(&f.build, sheet, entry, 0); !strings.Contains(reason, want) {
			t.Errorf("%s: %q", entry, reason)
		}
		before := *f.build.Features
		if _, _, _, err := AssumeWildShape(&f.build, sheet, nil, entry, 0); err == nil || f.build.Features.WildShapeSpent != before.WildShapeSpent || f.build.Features.WildShape != nil {
			t.Errorf("%s changed the fixture", entry)
		}
	}
	if reason := WildShapeReason(&resourceBuild(t, "druid", 2, 10).build, resourceBuild(t, "druid", 2, 10).sheet(), "wolf", 0); !strings.Contains(reason, "known form") {
		t.Errorf("no known form: %q", reason)
	}
}

// A form whose stat block has changed since is over.
func TestWildShapeOfAnotherRevisionIsOver(t *testing.T) {
	f := druidBuild(t, 8, "brown-bear")
	if _, _, _, err := AssumeWildShape(&f.build, f.sheet(), nil, "brown-bear", 0); err != nil {
		t.Fatal(err)
	}
	f.build.Features.WildShape.Revision += "-stale"
	if ActiveWildShape(&f.build, 10) != nil || WornShape(&f.build, 10) != nil || f.sheet().Defenses["armor-class"].Value == 11 {
		t.Fatal("a stale form still holds")
	}
}

func TestWildShapeStatisticsReplacePhysicalScoresAndKeepMentalOnes(t *testing.T) {
	// A level 2 Druid: Strength 16 (+3), Dexterity 14 (+2), Constitution 14
	// (+2), Intelligence 10, Wisdom 12 (+1), Charisma 10; Proficiency Bonus +2;
	// trained in Athletics, Arcana and History; saves Intelligence and Wisdom.
	f := druidBuild(t, 2, "wolf")
	plain := f.sheet()
	if plain.Skills["athletics"].Value != 5 || plain.Saves["wisdom"].Value != 3 {
		t.Fatalf("unshaped: athletics %d, Wisdom save %d", plain.Skills["athletics"].Value, plain.Saves["wisdom"].Value)
	}
	if _, _, _, err := AssumeWildShape(&f.build, plain, nil, "wolf", 100); err != nil {
		t.Fatal(err)
	}
	sheet := f.sheet()
	// The Wolf: Strength 14 (+2), Dexterity 15 (+2), Constitution 12 (+1).
	for name, want := range map[string][2]int{"strength": {14, 2}, "dexterity": {15, 2}, "constitution": {12, 1}, "intelligence": {10, 0}, "wisdom": {12, 1}, "charisma": {10, 0}} {
		if a := sheet.Abilities[name]; a.Score != want[0] || a.Modifier.Value != want[1] {
			t.Errorf("%s: %+v, want %v", name, a, want)
		}
	}
	// Retained proficiency at the Druid's own bonus on the Beast's modifier:
	// Athletics +2 +2, not the Druid's own +3 +2; saves stay proficient.
	for name, want := range map[string]int{"athletics": 4, "arcana": 2, "history": 2} {
		if got := sheet.Skills[name].Value; got != want {
			t.Errorf("%s: %d, want %d", name, got, want)
		}
	}
	for name, want := range map[string]int{"strength": 2, "constitution": 1, "intelligence": 2, "wisdom": 3, "charisma": 0} {
		if got := sheet.Saves[name].Value; got != want {
			t.Errorf("%s save: %d, want %d", name, got, want)
		}
	}
	// The Wolf's printed Perception +5 and Stealth +4 are gained: the Druid is
	// not trained in either, so its own modifiers are +1 and +2.
	if sheet.Skills["perception"].Value != 5 || sheet.Skills["stealth"].Value != 4 || sheet.PassivePerception.Value.Value != 15 {
		t.Errorf("Wolf proficiencies: perception %d, stealth %d, passive %d", sheet.Skills["perception"].Value, sheet.Skills["stealth"].Value, sheet.PassivePerception.Value.Value)
	}
	// The Wolf's Dexterity modifier gives the sheet's Initiative; Hit Points stay.
	if sheet.Defenses["initiative"].Value != 2 || sheet.HP.Value != f.hp || sheet.MaxHP.Value != f.hp {
		t.Errorf("initiative %d, HP %d/%d", sheet.Defenses["initiative"].Value, sheet.HP.Value, sheet.MaxHP.Value)
	}
	// Retained modifiers keep their sources, and a Beast-printed value names the form.
	if d := sheet.Skills["perception"].Derivation; len(d) != 1 || !strings.Contains(d[0].Label, "Wolf") {
		t.Errorf("perception derivation: %+v", d)
	}
}

func TestWildShapeUsesTheHigherModifierNeverBoth(t *testing.T) {
	// A Wisdom 20 (+5) Druid trained in Perception: +5 +2 = +7 beats the
	// Wolf's printed +5, and the two are never added.
	f := druidBuild(t, 2, "wolf")
	f.build.Abilities["wisdom"] = 20
	f.build.Skills = append(f.build.Skills, "perception")
	if _, _, _, err := AssumeWildShape(&f.build, f.sheet(), nil, "wolf", 100); err != nil {
		t.Fatal(err)
	}
	sheet := f.sheet()
	if got := sheet.Skills["perception"]; got.Value != 7 || len(got.Derivation) != 2 {
		t.Errorf("perception: %+v", got)
	}
	if sheet.PassivePerception.Value.Value != 17 {
		t.Errorf("passive Perception: %d", sheet.PassivePerception.Value.Value)
	}
	// The Brown Bear's Strength 17 (+3) and Perception +3 at level 8; an
	// untrained Druid takes the printed +3 over its own +1.
	f = druidBuild(t, 8, "brown-bear")
	if _, _, _, err := AssumeWildShape(&f.build, f.sheet(), nil, "brown-bear", 100); err != nil {
		t.Fatal(err)
	}
	sheet = f.sheet()
	if sheet.Abilities["strength"].Score != 17 || sheet.Skills["perception"].Value != 3 || sheet.Skills["athletics"].Value != 3+3 {
		t.Errorf("bear: strength %d perception %d athletics %d", sheet.Abilities["strength"].Score, sheet.Skills["perception"].Value, sheet.Skills["athletics"].Value)
	}
}

// A form's statistics replace the Druid's, so the traits of its species wait
// for the form to end; its Hit Points and class features stay.
func TestWildShapeSetsTheSpeciesTraitsAside(t *testing.T) {
	f := druidBuild(t, 5, "wolf")
	f.build.Species = &SpeciesRecord{ID: "dwarf"}
	f.hp += 5
	own := f.sheet()
	if _, _, _, err := AssumeWildShape(&f.build, own, nil, "wolf", 100); err != nil {
		t.Fatal(err)
	}
	poison := func(s ResistanceSource) bool { return s.DamageType == "poison" }
	darkvision := func(s SheetSense) bool { return s.ID == "darkvision" && s.Feet == 120 }
	shaped := f.sheet()
	if _, err := LeaveWildShape(&f.build, 200); err != nil {
		t.Fatal(err)
	}
	ended := f.sheet()
	for _, tc := range []struct {
		name  string
		sheet *CharacterSheet
		has   bool
	}{{"before", own, true}, {"in the form", shaped, false}, {"after", ended, true}} {
		save, _ := SpeciesSaveAdvantage(tc.sheet, "constitution", ConditionPoisoned)
		if slices.ContainsFunc(tc.sheet.Resistances, poison) != tc.has || slices.ContainsFunc(tc.sheet.Senses, darkvision) != tc.has || (save != "") != tc.has {
			t.Errorf("%s: %+v %+v %q", tc.name, tc.sheet.Resistances, tc.sheet.Senses, save)
		}
	}
	if shaped.HP.Value != own.HP.Value || !HasFeature(shaped, FeatureWildShape) {
		t.Fatalf("shaped: %+v", shaped)
	}
}
