package srd521

import (
	"encoding/json"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
)

func catalogueRecords(t *testing.T, name string) map[string]CharacterRecord {
	t.Helper()
	file, err := os.Open("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	catalogue, err := DecodeCharacterCatalogue(file)
	if err != nil {
		t.Fatal(err)
	}
	records := map[string]CharacterRecord{}
	for _, r := range catalogue.Records {
		records[r.ID] = r
	}
	return records
}

// Every package restates the pinned catalogue's items, quantities and GP.
func TestStartingEquipmentMatchesCatalogue(t *testing.T) {
	for class := range classStartingEquipment {
		record, ok := catalogueRecords(t, "character-"+class+".json")["srd-5.2.1:character/choice/"+class+"/starting-equipment"]
		if !ok || record.Select != 1 || len(record.Options) != len(StartingEquipmentIDs(class)) {
			t.Fatalf("%s: catalogue choice %+v", class, record)
		}
		for _, option := range record.Options {
			id := path.Base(option.Key)
			// The Monk's and Bard's package A hold a chosen tool or instrument.
			tool := ""
			if (class == "monk" || class == "bard") && id == EquipmentPackageA {
				tool = "lute"
			}
			pack, ok := StartingEquipmentFor(class, id, tool)
			if !ok {
				t.Fatalf("%s: no package %s", class, id)
			}
			want, got := map[string]int{}, map[string]int{"gp": pack.Gold}
			for key, quantity := range option.Quantities {
				// The Fighter's catalogue names the armor by its short mechanic
				// key; the inventory uses the equipment catalogue's slug.
				id := path.Base(key)
				if id == "studded-leather" {
					id = "studded-leather-armor"
				}
				want[id] = quantity
			}
			// Every Wizard has the spellbook its class gives it.
			if class == "wizard" {
				want[SpellbookID] = 1
			}
			for _, item := range pack.Items {
				if item.ID == tool && tool != "" {
					if class == "bard" {
						item.ID = "musical-instruments"
					} else {
						item.ID = "chosen-proficient-tool"
					}
				}
				got[item.ID] = item.Quantity
			}
			if !maps.Equal(want, got) {
				t.Fatalf("%s %s: got %v want %v", class, id, got, want)
			}
		}
	}
	for _, bad := range [][2]string{{"barbarian", "c"}, {"barbarian", ""}, {"fighter", "d"}, {"fighter", ""}, {"bard", "a"}, {"monk", "a"}} {
		if _, ok := StartingEquipmentPackage(bad[0], bad[1]); ok {
			t.Fatalf("offered %v", bad)
		}
	}
	// A caller can't change the shared table through a returned package.
	pack, _ := StartingEquipmentPackage("barbarian", "a")
	pack.Items[0].Quantity = 99
	if again, _ := StartingEquipmentPackage("barbarian", "a"); again.Items[0].Quantity != 1 {
		t.Fatal("package aliases the table")
	}
}

// Each subclass feature and its level restate the catalogue's class-level
// prerequisite.
func TestSubclassFeaturesMatchCatalogueLevels(t *testing.T) {
	for _, subclass := range subclasses {
		records := catalogueRecords(t, "character-"+map[string]string{"barbarian": "berserker", "bard": "college-of-lore", "cleric": "life-domain", "druid": "circle-of-the-land", "fighter": "champion", "monk": "open-hand", "paladin": "devotion", "sorcerer": "draconic", "wizard": "evoker", "ranger": "hunter", "rogue": "thief", "warlock": "fiend"}[subclass.Class]+".json")
		if _, ok := records[subclass.SourceID()]; !ok {
			t.Fatalf("no catalogue subclass %s", subclass.SourceID())
		}
		want := map[string]int{}
		for id, r := range records {
			if r.Kind != "feature" {
				continue
			}
			for _, ref := range r.PrerequisiteRefs {
				requirement := records[ref].Requirement
				if requirement != nil && strings.HasSuffix(requirement.Key, "/class-level") {
					want[id] = requirement.Parameters["minimum-level"]
				}
			}
		}
		got := map[string]int{}
		for _, feature := range subclass.Features {
			got[subclass.FeatureSourceID(feature.ID)] = feature.Level
		}
		if !maps.Equal(want, got) {
			t.Fatalf("%s: got %v want %v", subclass.ID, got, want)
		}
		for level := 1; level <= 20; level++ {
			count := 0
			for _, minimum := range want {
				if minimum <= level {
					count++
				}
			}
			if len(subclass.FeaturesAt(level)) != count {
				t.Fatalf("%s level %d: %v", subclass.ID, level, subclass.FeaturesAt(level))
			}
		}
	}
}

type creationVitals struct{ level, hp, xp int }

func creationBuild(class string) Build {
	return Build{Class: class, Armor: "none", HitDice: 1, Abilities: map[string]int{"strength": 14, "dexterity": 12, "constitution": 14, "intelligence": 10, "wisdom": 10, "charisma": 10}, Skills: []string{"survival"},
		CreationChoices: &CreationChoiceFixture{Profile: CreationChoiceFixtureProfile, Entitled: true}}
}

func projectCreation(b Build, v creationVitals) (*CharacterSheet, error) {
	data, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		return nil, err
	}
	return Project(data, v.level, v.hp, v.hp, v.xp)
}

func TestBarbarianLevelOneAdmissionNeedsCompleteOriginAndMasteries(t *testing.T) {
	history := []LanguageStep{{Language: "Dwarvish"}, {Language: "Elvish"}}
	languages, complete, err := CreationLanguages(history)
	if err != nil || !complete {
		t.Fatal(err, complete)
	}
	origin := OriginRecord{Version: "5.2.1", Background: "soldier", Alignment: "Neutral", Method: "standard", Assigned: []int{15, 14, 13, 12, 10, 8}, Adjustment: map[string]int{"strength": 2, "dexterity": 1}, History: history, Languages: languages}
	scores, err := origin.FinalScores()
	if err != nil {
		t.Fatal(err)
	}
	b := creationBuild("barbarian")
	b.Abilities = scores
	b.CreationChoices.Origin = &origin
	b.CreationChoices.BarbarianAdmission = &BarbarianAdmission{Origin: BarbarianOrigin{Class: "barbarian", Species: "human", Background: "soldier", SpeciesSkill: "perception", ClassSkills: []string{"animal-handling", "survival"}}, Masteries: []string{"Greataxe", "Handaxe"}}
	p, err := PreviewBarbarianOrigin(b.CreationChoices.BarbarianAdmission.Origin)
	if err != nil {
		t.Fatal(err)
	}
	b.Skills = nil
	for _, skill := range p.Skills {
		b.Skills = append(b.Skills, skill.Skill)
	}
	vitals := creationVitals{level: 1, hp: 12 + abilityModifier(scores["constitution"]), xp: 0}
	sheet, err := projectCreation(b, vitals)
	if err != nil || len(sheet.CreationChoices) != 2 {
		t.Fatalf("available admission: %v %+v", err, sheet)
	}
	feature, err := b.CreationChoices.BarbarianFeatureFixture(&b, 1)
	if err != nil || feature.Profile != FeatureFixtureProfile || !feature.Entitled || !slices.Equal(feature.BarbarianChoices.Masteries, []string{"Greataxe", "Handaxe"}) {
		t.Fatalf("feature=%+v err=%v", feature, err)
	}
	b.CreationChoices.BarbarianAdmission.Masteries[1] = "Greataxe"
	if sheet, err := projectCreation(b, vitals); err == nil || sheet != nil {
		t.Fatalf("accepted repeated mastery: %+v", sheet)
	}
}

func TestFighterLevelOneAdmissionNeedsCompleteOriginStyleAndMasteries(t *testing.T) {
	history := []LanguageStep{{Language: "Dwarvish"}, {Language: "Elvish"}}
	languages, complete, err := CreationLanguages(history)
	if err != nil || !complete {
		t.Fatal(err, complete)
	}
	origin := OriginRecord{Version: "5.2.1", Background: "soldier", Alignment: "Neutral", Method: "standard", Assigned: []int{15, 14, 13, 12, 10, 8}, Adjustment: map[string]int{"strength": 2, "dexterity": 1}, History: history, Languages: languages}
	scores, err := origin.FinalScores()
	if err != nil {
		t.Fatal(err)
	}
	b := creationBuild("fighter")
	b.Abilities = scores
	b.CreationChoices.Origin = &origin
	b.CreationChoices.FighterAdmission = &FighterAdmission{Origin: ClassOrigin{Class: "fighter", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"acrobatics", "perception"}}, Style: "defense", Masteries: []string{"Greataxe", "Handaxe", "Longsword"}}
	p, err := PreviewClassOrigin(b.CreationChoices.FighterAdmission.Origin)
	if err != nil {
		t.Fatal(err)
	}
	b.Skills = nil
	for _, skill := range p.Skills {
		b.Skills = append(b.Skills, skill.Skill)
	}
	vitals := creationVitals{level: 1, hp: 10 + abilityModifier(scores["constitution"]), xp: 0}
	sheet, err := projectCreation(b, vitals)
	if err != nil || len(sheet.CreationChoices) != 3 {
		t.Fatalf("available admission: %v %+v", err, sheet)
	}
	feature, err := b.CreationChoices.FighterFeatureFixture(&b, 1)
	if err != nil || feature.Profile != FeatureFixtureProfile || !feature.Entitled || feature.FighterChoices.Style != "defense" || !slices.Equal(feature.FighterChoices.Masteries, []string{"Greataxe", "Handaxe", "Longsword"}) {
		t.Fatalf("feature=%+v err=%v", feature, err)
	}
	b.CreationChoices.FighterAdmission.Masteries[2] = "Handaxe"
	if sheet, err := projectCreation(b, vitals); err == nil || sheet != nil {
		t.Fatalf("accepted repeated mastery: %+v", sheet)
	}
}

func creationFixtureVitals(class string, level int) creationVitals {
	c := creationChoiceClasses[class]
	if level == 1 {
		return creationVitals{1, c.hitDie + 2, 0}
	}
	return creationVitals{3, c.hitDie + 2 + 2*(c.perLevel+2), 900}
}

func TestCreationChoiceFixtureOffersOnlyItsOwnOpenChoice(t *testing.T) {
	cases := map[int]map[string][]string{
		1: {"barbarian": {"a", "b"}, "druid": {"a", "b"}, "fighter": {"a", "b", "c"}, "ranger": {"a", "b"}, "sorcerer": {"a", "b"}, "wizard": {"a", "b"}},
		3: {"barbarian": {"berserker"}, "bard": {"college-of-lore"}, "cleric": {"life-domain"}, "druid": {"circle-of-the-land"}, "monk": {"warrior-of-the-open-hand"}, "paladin": {"oath-of-devotion"}, "sorcerer": {"draconic-sorcery"}, "warlock": {"fiend-patron"}, "wizard": {"evoker"}},
	}
	for level, classes := range cases {
		for class, want := range classes {
			sheet, err := projectCreation(creationBuild(class), creationFixtureVitals(class, level))
			if err != nil {
				t.Fatalf("%s %d: %v", class, level, err)
			}
			got := []string{}
			for _, choice := range sheet.CreationChoices {
				got = append(got, choice.EntryID)
			}
			if !slices.Equal(got, want) || len(sheet.Capabilities) != 0 || !IsClassFixture(sheet) || sheet.Proficiency.Value != 2 {
				t.Fatalf("%s %d: %v %+v", class, level, got, sheet)
			}
			if _, ok := sheet.Defenses["armor-class"]; ok {
				t.Fatalf("%s %d derives an Armor Class", class, level)
			}
		}
	}
}

func TestCreationChoiceResolvesOnceAndGrantsAtOrBelowClassLevel(t *testing.T) {
	for _, subclass := range subclasses {
		b := creationBuild(subclass.Class)
		v := creationFixtureVitals(subclass.Class, 3)
		sheet, err := projectCreation(b, v)
		if err != nil {
			t.Fatal(err)
		}
		// Foreign and unknown subclasses and the other kind of choice refuse.
		for _, other := range subclasses {
			if other.ID == subclass.ID {
				continue
			}
			if _, err := ResolveCreationChoice(sheet, subclass.Class, 3, ChooseSubclass, other.ID); err == nil {
				t.Fatalf("%s took %s", subclass.Class, other.ID)
			}
		}
		for _, bad := range [][2]string{{ChooseSubclass, ""}, {ChooseSubclass, "battle-master"}, {ChooseStartingEquipment, "a"}, {ChooseStartingEquipment, subclass.ID}} {
			if _, err := ResolveCreationChoice(sheet, subclass.Class, 3, bad[0], bad[1]); err == nil {
				t.Fatalf("%s resolved %v", subclass.Class, bad)
			}
		}
		receipt, err := ResolveCreationChoice(sheet, subclass.Class, 3, ChooseSubclass, subclass.ID)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{}
		for _, feature := range subclass.FeaturesAt(3) {
			want = append(want, subclass.FeatureSourceID(feature.ID))
		}
		if !slices.Equal(receipt.GrantIDs, want) || b.CreationChoices.Subclass != "" {
			t.Fatalf("%s: %+v", subclass.ID, receipt)
		}
		receipt.Apply(b.CreationChoices)
		if subclass.ID == DraconicSorcery {
			v.hp += 3
		}
		after, err := projectCreation(b, v)
		if err != nil {
			t.Fatal(err)
		}
		if len(after.CreationChoices) != 0 || len(after.Capabilities) != len(want)+1 || slices.ContainsFunc(after.Capabilities, func(c Capability) bool {
			return c.Playable != (subclass.ID == "champion" && (c.ID == ImprovedCritical || c.ID == RemarkableAthlete))
		}) {
			t.Fatalf("%s: %+v", subclass.ID, after.Capabilities)
		}
		if _, err := ResolveCreationChoice(after, subclass.Class, 3, ChooseSubclass, subclass.ID); err == nil {
			t.Fatal("chose twice")
		}
	}
	b := creationBuild("ranger")
	v := creationFixtureVitals("ranger", 1)
	sheet, err := projectCreation(b, v)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := ResolveCreationChoice(sheet, "ranger", 1, ChooseStartingEquipment, "a")
	if err != nil || receipt.GoldPieces != 7 || len(receipt.Items) != 8 || !strings.Contains(receipt.Reason, "Studded Leather Armor") || !strings.Contains(receipt.Reason, "Arrows (20)") {
		t.Fatalf("%v %+v", err, receipt)
	}
	receipt.Apply(b.CreationChoices)
	after, err := projectCreation(b, v)
	if err != nil || len(after.CreationChoices) != 0 {
		t.Fatalf("%v %+v", err, after)
	}
	// The Fighter takes exactly one of three packages: A and B are items and
	// Gold Pieces, C is 155 Gold Pieces only (#730).
	fighter := creationBuild("fighter")
	fv := creationFixtureVitals("fighter", 1)
	sheet, err = projectCreation(fighter, fv)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		entry       string
		gold, items int
		has         string
	}{{"a", 4, 5, "Javelin (8)"}, {"b", 11, 7, "Arrows (20)"}, {"c", 155, 0, "155 GP"}} {
		r, err := ResolveCreationChoice(sheet, "fighter", 1, ChooseStartingEquipment, c.entry)
		if err != nil || r.GoldPieces != c.gold || len(r.Items) != c.items || !strings.Contains(r.Reason, c.has) {
			t.Fatalf("fighter %s: %v %+v", c.entry, err, r)
		}
	}
	for _, bad := range []string{"d", "ab", ""} {
		if _, err := ResolveCreationChoice(sheet, "fighter", 1, ChooseStartingEquipment, bad); err == nil {
			t.Fatalf("fighter took %q", bad)
		}
	}
	r, _ := ResolveCreationChoice(sheet, "fighter", 1, ChooseStartingEquipment, "c")
	r.Apply(fighter.CreationChoices)
	if after, err := projectCreation(fighter, fv); err != nil || len(after.CreationChoices) != 0 {
		t.Fatalf("fighter after C: %v %+v", err, after)
	}
}

func TestCreationChoiceFixtureRejectsUnsupportedBuilds(t *testing.T) {
	for name, test := range map[string]struct {
		class string
		level int
		edit  func(*Build, *creationVitals)
	}{
		"not entitled":              {"barbarian", 3, func(b *Build, _ *creationVitals) { b.CreationChoices.Entitled = false }},
		"unknown profile":           {"barbarian", 3, func(b *Build, _ *creationVitals) { b.CreationChoices.Profile = "other" }},
		"subclass before level 3":   {"barbarian", 1, func(b *Build, _ *creationVitals) { b.CreationChoices.Subclass = "berserker" }},
		"level 2":                   {"barbarian", 3, func(_ *Build, v *creationVitals) { v.level = 2 }},
		"level 4":                   {"barbarian", 3, func(_ *Build, v *creationVitals) { v.level = 4 }},
		"XP below the level":        {"barbarian", 3, func(_ *Build, v *creationVitals) { v.xp = 899 }},
		"foreign saved subclass":    {"bard", 3, func(b *Build, _ *creationVitals) { b.CreationChoices.Subclass = "berserker" }},
		"Draconic on a Wizard":      {"wizard", 3, func(b *Build, _ *creationVitals) { b.CreationChoices.Subclass = "draconic-sorcery" }},
		"Evoker on a Sorcerer":      {"sorcerer", 3, func(b *Build, _ *creationVitals) { b.CreationChoices.Subclass = "evoker" }},
		"an unknown Sorcerer path":  {"sorcerer", 3, func(b *Build, _ *creationVitals) { b.CreationChoices.Subclass = "wild-magic" }},
		"Draconic before level 3":   {"sorcerer", 1, func(b *Build, _ *creationVitals) { b.CreationChoices.Subclass = "draconic-sorcery" }},
		"Evoker at level 2":         {"wizard", 3, func(b *Build, v *creationVitals) { b.CreationChoices.Subclass = "evoker"; v.level = 2 }},
		"later equipment":           {"druid", 3, func(b *Build, _ *creationVitals) { b.CreationChoices.EquipmentPackage = "a" }},
		"unknown saved package":     {"wizard", 1, func(b *Build, _ *creationVitals) { b.CreationChoices.EquipmentPackage = "c" }},
		"unknown Fighter package":   {"fighter", 1, func(b *Build, _ *creationVitals) { b.CreationChoices.EquipmentPackage = "d" }},
		"unsupported Fighter path":  {"fighter", 3, func(b *Build, _ *creationVitals) { b.CreationChoices.Subclass = "battle-master" }},
		"cleric equipment":          {"cleric", 1, func(*Build, *creationVitals) {}},
		"bard equipment":            {"bard", 1, func(*Build, *creationVitals) {}},
		"unsupported class":         {"wizard", 1, func(b *Build, _ *creationVitals) { b.Class = "monk" }},
		"armor":                     {"barbarian", 1, func(b *Build, _ *creationVitals) { b.Armor = "chain-mail" }},
		"another class's resources": {"barbarian", 1, func(b *Build, _ *creationVitals) { b.SecondWind = 1 }},
		"another fixture": {"barbarian", 1, func(b *Build, _ *creationVitals) {
			b.Barbarian = &BarbarianFixture{Profile: BarbarianFixtureProfile, Entitled: true, UnarmoredArmorClass: 12}
		}},
		"expertise": {"bard", 3, func(b *Build, _ *creationVitals) { b.Expertise = []string{"survival"} }},
	} {
		b := creationBuild(test.class)
		v := creationVitals{1, 8, 0}
		if _, ok := creationChoiceClasses[test.class]; ok {
			v = creationFixtureVitals(test.class, test.level)
		}
		test.edit(&b, &v)
		if sheet, err := projectCreation(b, v); err == nil {
			t.Errorf("%s: projected %s", name, sheet.Scope)
		}
	}
}

func TestHumanClericStartingEquipmentPackages(t *testing.T) {
	for _, test := range []struct {
		choice            string
		gold, armorClass  int
		items             int
		armor             string
		shield, errWanted bool
	}{
		{choice: "", gold: 118, armorClass: 11, items: 5, armor: "none"},
		{choice: "b", gold: 118, armorClass: 11, items: 5, armor: "none"},
		// Chain shirt 13 + Dexterity 1 + Shield 2.
		{choice: "a", gold: 15, armorClass: 16, items: 10, armor: "chain-shirt", shield: true},
		{choice: "c", errWanted: true},
		{choice: "A", errWanted: true},
	} {
		build, err := SupportedBuildForConcept("Human Cleric", "Acolyte")
		if err != nil {
			t.Fatal(err)
		}
		if err := build.ChooseEquipment(test.choice); (err != nil) != test.errWanted {
			t.Fatalf("%q: %v", test.choice, err)
		}
		if test.errWanted {
			continue
		}
		stats, err := build.Stats()
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct {
			Build Build `json:"srd521"`
		}
		if err := json.Unmarshal(stats, &envelope); err != nil {
			t.Fatal(err)
		}
		sheet, err := Project(stats, 1, 10, 10, 0)
		if err != nil {
			t.Fatalf("%q: %v", test.choice, err)
		}
		if build.Gold != test.gold || len(build.Equipment) != test.items || envelope.Build.Armor != test.armor || envelope.Build.Shield != test.shield || sheet.Defenses["armor-class"].Value != test.armorClass {
			t.Fatalf("%q: %d %v %+v %+v", test.choice, build.Gold, build.Equipment, envelope.Build, sheet.Defenses["armor-class"])
		}
	}
	fighter, err := SupportedBuildForConcept("Human Fighter", "Soldier")
	if err != nil {
		t.Fatal(err)
	}
	for _, choice := range []string{"a", "b"} {
		if err := fighter.ChooseEquipment(choice); err == nil {
			t.Fatalf("Fighter took Cleric package %s", choice)
		}
	}
}

func TestChampionFixtureSourceBoundaries(t *testing.T) {
	for _, row := range []struct{ level, want int }{{3, 2}, {6, 2}, {7, 3}, {9, 3}, {10, 4}, {14, 4}, {15, 5}, {17, 5}, {18, 8}, {20, 8}} {
		b := creationBuild("fighter")
		b.CreationChoices.Subclass = "champion"
		v := creationVitals{row.level, 12 + 8*(row.level-1), experienceByLevel[row.level-1]}
		s, err := projectCreation(b, v)
		if err != nil || len(s.CreationChoices) != 0 || len(s.Capabilities) != row.want+1 {
			t.Fatalf("Champion %d: %+v, %v", row.level, s, err)
		}
		for _, capability := range s.Capabilities {
			if capability.Playable != (capability.ID == RemarkableAthlete || capability.ID == ImprovedCritical || capability.ID == SuperiorCritical || capability.ID == HeroicRally || capability.ID == HeroicWarrior || capability.ID == DefyDeath) || !strings.Contains(capability.SourceID, "/fighter/champion") {
				t.Fatalf("Champion %d source-only capability: %+v", row.level, capability)
			}
		}
	}
	for _, bad := range []struct {
		class, subclass string
		level           int
		entitled        bool
	}{{"fighter", "champion", 2, true}, {"fighter", "", 15, true}, {"fighter", "thief", 3, true}, {"cleric", "champion", 3, true}, {"fighter", "champion", 3, false}} {
		b := creationBuild(bad.class)
		b.CreationChoices.Subclass, b.CreationChoices.Entitled = bad.subclass, bad.entitled
		if s, err := projectCreation(b, creationVitals{bad.level, 12 + 8*(bad.level-1), experienceByLevel[bad.level-1]}); err == nil {
			t.Fatalf("forged Champion state %+v projected %+v", bad, s)
		}
	}
}

func TestBardLevelOneAdmission(t *testing.T) {
	history := []LanguageStep{{Language: "Dwarvish"}, {Language: "Elvish"}}
	languages, complete, err := CreationLanguages(history)
	if err != nil || !complete {
		t.Fatal(err, complete)
	}
	origin := OriginRecord{Version: "5.2.1", Background: "soldier", Alignment: "Neutral", Method: "standard", Assigned: []int{15, 14, 13, 12, 10, 8}, Adjustment: map[string]int{"strength": 2, "dexterity": 1}, History: history, Languages: languages}
	b := creationBuild("bard")
	b.Abilities, err = origin.FinalScores()
	if err != nil {
		t.Fatal(err)
	}
	a := &BardAdmission{
		Origin:      ClassOrigin{Class: "bard", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"investigation", "history", "performance"}},
		Instruments: []string{"lute", "lyre", "viol"},
		Spells:      []string{MendingSpell, PrestidigitationSpell, CureWoundsSpell, DetectMagicID, SleepSpell, ThunderwaveSpell},
	}
	f := b.CreationChoices
	f.Origin, f.BardAdmission = &origin, a
	provenance, err := PreviewClassOrigin(a.Origin)
	if err != nil {
		t.Fatal(err)
	}
	b.Skills = nil
	for _, skill := range provenance.Skills {
		b.Skills = append(b.Skills, skill.Skill)
	}
	v := creationVitals{level: 1, hp: 8 + abilityModifier(b.Abilities["constitution"])}
	// Taking gold does not require a fourth instrument.
	sheet, err := projectCreation(b, v)
	if err != nil || len(sheet.CreationChoices) != 1 || sheet.CreationChoices[0].EntryID != EquipmentPackageB {
		t.Fatalf("gold choice: %v", err)
	}
	f.Tool, a.Instrument = "flute", "flute"
	sheet, err = projectCreation(b, v)
	if err != nil || len(sheet.CreationChoices) != 2 {
		t.Fatalf("starting packages: %v", err)
	}
	features, casting, err := f.BardFeatureFixture(&b, 1)
	if err != nil || !features.Entitled || !slices.Equal(casting.SpellCohort.Spells, a.Spells) {
		t.Fatal("admission", err)
	}
	for _, field := range []*string{&a.Instruments[0], &a.Origin.ClassSkills[0], &a.Spells[0]} {
		original := *field
		*field = "unknown"
		if f.validBardAdmission(&b, 1) {
			t.Fatal("unknown selection accepted", original)
		}
		*field = original
	}
	a.Origin.ClassSkills[0] = "insight"
	if f.validBardAdmission(&b, 1) {
		t.Fatal("granted a species skill twice")
	}
}

func TestSorcererLevelOneAdmission(t *testing.T) {
	history := []LanguageStep{{Language: "Dwarvish"}, {Language: "Elvish"}}
	languages, complete, err := CreationLanguages(history)
	if err != nil || !complete {
		t.Fatal(err, complete)
	}
	origin := OriginRecord{Version: "5.2.1", Background: "soldier", Alignment: "Neutral", Method: "standard", Assigned: []int{15, 14, 13, 12, 10, 8}, Adjustment: map[string]int{"strength": 2, "dexterity": 1}, History: history, Languages: languages}
	b := creationBuild("sorcerer")
	b.Abilities, err = origin.FinalScores()
	if err != nil {
		t.Fatal(err)
	}
	a := &SorcererAdmission{Origin: ClassOrigin{Class: "sorcerer", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"arcana", "persuasion"}}, Spells: []string{FireBoltSpell, RayOfFrostSpell, ShockingGraspSpell, AcidSplashSpell, CharmPersonSpell, ShieldSpell}}
	f := b.CreationChoices
	f.Origin, f.SorcererAdmission = &origin, a
	provenance, err := PreviewClassOrigin(a.Origin)
	if err != nil {
		t.Fatal(err)
	}
	b.Skills = nil
	for _, skill := range provenance.Skills {
		b.Skills = append(b.Skills, skill.Skill)
	}
	v := creationVitals{level: 1, hp: 6 + abilityModifier(b.Abilities["constitution"])}
	sheet, err := projectCreation(b, v)
	if err != nil || len(sheet.CreationChoices) != 2 {
		t.Fatalf("starting packages: %v", err)
	}
	features, casting, err := f.SorcererFeatureFixture(&b, 1)
	if err != nil || !features.Entitled || !slices.Equal(casting.SpellCohort.Spells, a.Spells) {
		t.Fatal("admission", err)
	}
	for _, field := range []*string{&a.Origin.ClassSkills[0], &a.Spells[0]} {
		original := *field
		*field = "unknown"
		if f.validSorcererAdmission(&b, 1) {
			t.Fatal("unknown selection accepted", original)
		}
		*field = original
	}
	for _, bad := range [][]string{
		{FireBoltSpell, FireBoltSpell, ShockingGraspSpell, AcidSplashSpell, CharmPersonSpell, ShieldSpell},
		{FireBoltSpell, RayOfFrostSpell, ShockingGraspSpell, AcidSplashSpell, FireballSpell, ShieldSpell},
		{FireBoltSpell, RayOfFrostSpell, ShockingGraspSpell, AcidSplashSpell, CharmPersonSpell},
	} {
		a.Spells = bad
		if f.validSorcererAdmission(&b, 1) {
			t.Fatalf("invalid spells admitted: %v", bad)
		}
	}
}
