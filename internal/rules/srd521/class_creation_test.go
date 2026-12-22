package srd521

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// firstChoices takes the first offered options of every pick a Human of a class
// makes.
func firstChoices(class *ClassCreation, background string) StartingChoices {
	return firstSpeciesChoices("human", "", class, background)
}

// firstSpeciesChoices does the same for any species, with a set lineage.
func firstSpeciesChoices(species, lineage string, class *ClassCreation, background string) StartingChoices {
	c := StartingChoices{Species: species, Lineage: lineage, Alignment: "Neutral Good"}
	for _, p := range CreationOptions().Picks(species, class.ID) {
		if p.Field == "lineage" && lineage != "" {
			continue
		}
		ids := []string{}
		for _, o := range p.Offered(background, &c)[:p.Required(&c)] {
			ids = append(ids, o.ID)
		}
		c.Pick(p.Field, ids)
	}
	return c
}

// confirmed is the record a confirmed equipment package saves.
func confirmed(t *testing.T, build *SupportedBuild) []byte {
	t.Helper()
	b := *build.pending
	f, err := b.CreationChoices, error(nil)
	switch b.Class {
	case "barbarian":
		b.Features, err = f.BarbarianFeatureFixture(&b, 1)
	case "bard":
		b.Features, b.Casting, err = f.BardFeatureFixture(&b, 1)
	case "cleric":
		b.Features, b.Casting, err = f.ClericFeatureFixture(&b, 1)
	case "druid":
		b.Features, b.Casting, err = f.DruidFeatureFixture(&b, 1)
	case "fighter":
		b.Features, err = f.FighterFeatureFixture(&b, 1)
	case "monk":
		b.Monk, err = f.MonkFeatureFixture(&b, 1)
	case "paladin":
		b.Features, b.Casting, err = f.PaladinFeatureFixture(&b, 1)
	case "ranger":
		b.Features, b.Casting, err = f.RangerFeatureFixture(&b, 1)
	case "rogue":
		b.Features, b.Expertise, err = f.RogueFeatureFixture(&b, 1)
	case "sorcerer":
		b.Features, b.Casting, err = f.SorcererFeatureFixture(&b, 1)
	case "warlock":
		b.Features, b.Casting, err = f.WarlockFeatureFixture(&b, 1)
	case "wizard":
		b.Features, b.Casting, err = f.WizardFeatureFixture(&b, 1)
	}
	if err != nil {
		t.Fatal(err)
	}
	if b.Casting == nil {
		b.Casting = SpeciesCasting(&b, b.Class)
	}
	b.CreationChoices = nil
	stats, err := json.Marshal(map[string]any{"srd521": b})
	if err != nil {
		t.Fatal(err)
	}
	return stats
}

func TestCreationMakesEveryClassWithEveryBackground(t *testing.T) {
	catalogue := CreationOptions()
	if len(catalogue.Classes) != 12 || len(catalogue.Backgrounds) != 4 || len(catalogue.Alignments) != 6 {
		t.Fatalf("catalogue: %d classes, %d backgrounds, %d alignments", len(catalogue.Classes), len(catalogue.Backgrounds), len(catalogue.Alignments))
	}
	for _, class := range catalogue.Classes {
		for _, bg := range catalogue.Backgrounds {
			t.Run(class.ID+"/"+bg.ID, func(t *testing.T) {
				build, err := SupportedBuildForChoices(class.Name, bg.Name, firstChoices(&class, bg.ID))
				if err != nil {
					t.Fatal(err)
				}
				stats, err := build.Stats()
				if err != nil {
					t.Fatal(err)
				}
				hp := build.StartingHP()
				sheet, err := Project(stats, 1, hp, hp, 0)
				if err != nil {
					t.Fatal(err)
				}
				if packs := StartingEquipmentIDs(class.ID); len(sheet.CreationChoices) != len(packs) || sheet.CreationChoices[0].Kind != ChooseStartingEquipment {
					t.Fatalf("pending choices: %+v", sheet.CreationChoices)
				}
				sheet, err = Project(confirmed(t, build), 1, hp, hp, 0)
				if err != nil {
					t.Fatal(err)
				}
				if hp != sheet.MaxHP.Value || hp != class.HitDie+abilityModifier(build.Abilities["constitution"]) {
					t.Fatalf("HP %d, sheet %d", hp, sheet.MaxHP.Value)
				}
				for _, skill := range build.Proficiencies {
					if sheet.Skills[skill].Value < abilityModifier(build.Abilities[skillAbilities[skill]])+2 {
						t.Errorf("%s is not proficient: %+v", skill, sheet.Skills[skill])
					}
				}
			})
		}
	}
}

// Every spell and invocation creation offers must be one the new character can
// use: choosing it alone still makes a lawful build whose sheet casts it.
func TestCreationOffersOnlyPlayableSpells(t *testing.T) {
	for _, class := range CreationOptions().Classes {
		for _, p := range class.Picks {
			if !slices.Contains([]string{"cantrips", "prepared", "invocation"}, p.Field) {
				continue
			}
			for _, option := range p.Options {
				c := firstChoices(&class, class.Background)
				if p.Field == "prepared" && class.ID == "wizard" && !slices.Contains(c.Book, option.ID) {
					c.Book[0] = option.ID
					c.Prepared = slices.Clone(c.Book[:4])
				}
				if picked := c.Picked(p.Field); !slices.Contains(picked, option.ID) {
					picked = slices.Clone(picked)
					picked[0] = option.ID
					c.Pick(p.Field, picked)
				}
				build, err := SupportedBuildForChoices(class.ID, class.Background, c)
				if err != nil {
					t.Errorf("%s %s: %v", class.ID, option.ID, err)
					continue
				}
				hp := build.StartingHP()
				sheet, err := Project(confirmed(t, build), 1, hp, hp, 0)
				if err != nil {
					t.Errorf("%s %s: %v", class.ID, option.ID, err)
					continue
				}
				if p.Field == "invocation" {
					continue
				}
				entry := option.ID
				if entry == BlessSpell {
					entry = map[string]string{"paladin": PaladinBlessEntry, "cleric": ClericBlessEntry}[class.ID]
				} else {
					var env struct {
						Build Build `json:"srd521"`
					}
					if json.Unmarshal(confirmed(t, build), &env) != nil || !CohortEntitledAt(&env.Build, 1, entry) {
						t.Errorf("%s: %s is offered but refused when cast", class.ID, entry)
					}
				}
				if sheet.Spellcasting == nil || !slices.ContainsFunc(sheet.Spellcasting.Spells, func(s Spell) bool { return s.ID == entry && s.Playable }) {
					t.Errorf("%s: %s is offered but the sheet cannot cast it", class.ID, option.ID)
				}
			}
		}
	}
}

func TestCreationRefusesUnlawfulChoices(t *testing.T) {
	class := func(id string) StartingChoices {
		c, _ := CreationOptions().Class(id)
		return firstChoices(c, c.Background)
	}
	for name, tc := range map[string]struct {
		class, background string
		edit              func(*StartingChoices)
	}{
		"unknown class":               {"artificer", "sage", nil},
		"unknown background":          {"fighter", "noble", nil},
		"one skill too few":           {"rogue", "criminal", func(c *StartingChoices) { c.ClassSkills = c.ClassSkills[:3] }},
		"one skill too many":          {"fighter", "soldier", func(c *StartingChoices) { c.ClassSkills = append(slices.Clone(c.ClassSkills), "survival") }},
		"repeated skill":              {"fighter", "soldier", func(c *StartingChoices) { c.ClassSkills = []string{"history", "history"} }},
		"background's own skill":      {"fighter", "soldier", func(c *StartingChoices) { c.ClassSkills = []string{"history", "athletics"} }},
		"skill off the list":          {"wizard", "sage", func(c *StartingChoices) { c.ClassSkills = []string{"insight", "stealth"} }},
		"spell off the list":          {"cleric", "acolyte", func(c *StartingChoices) { c.Prepared[0] = "magic-missile" }},
		"level 2 spell":               {"bard", "acolyte", func(c *StartingChoices) { c.Prepared[0] = "invisibility" }},
		"extra cantrip":               {"cleric", "acolyte", func(c *StartingChoices) { c.Order = DivineOrderProtector; c.Cantrips = append(c.Cantrips, "light") }},
		"Thaumaturge short a cantrip": {"cleric", "acolyte", func(c *StartingChoices) { c.Order = DivineOrderThaumaturge }},
		"prepared outside the book": {"wizard", "sage", func(c *StartingChoices) {
			c.Prepared[0] = "thunderwave"
			c.Book = slices.DeleteFunc(c.Book, func(s string) bool { return s == "thunderwave" })
		}},
		"unproficient Expertise": {"rogue", "criminal", func(c *StartingChoices) { c.Expertise[0] = "religion" }},
		"known language":         {"rogue", "criminal", func(c *StartingChoices) { c.Language = "Elvish" }},
		"no language":            {"rogue", "criminal", func(c *StartingChoices) { c.Language = "" }},
		"background's tool": {"monk", "acolyte", func(c *StartingChoices) {
			c.ClassSkills = []string{"acrobatics", "athletics"}
			c.Tool = "calligraphers-supplies"
		}},
		"a Paladin's Fighting Style": {"paladin", "soldier", func(c *StartingChoices) { c.Style = "defense" }},
		"ranged Barbarian mastery":   {"barbarian", "soldier", func(c *StartingChoices) { c.Masteries[0] = "Longbow" }},
		"Hunter's Mark as a choice":  {"ranger", "soldier", func(c *StartingChoices) { c.Prepared[0] = HuntersMarkSpell }},
		"no size":                    {"fighter", "soldier", func(c *StartingChoices) { c.Size = "" }},
		"Evil alignment":             {"fighter", "soldier", func(c *StartingChoices) { c.Alignment = "Lawful Evil" }},
	} {
		t.Run(name, func(t *testing.T) {
			c := StartingChoices{}
			if tc.class != "artificer" {
				c = class(tc.class)
			}
			if tc.edit != nil {
				tc.edit(&c)
			}
			build, err := SupportedBuildForChoices(tc.class, tc.background, c)
			if err == nil {
				t.Fatalf("accepted %+v", build)
			}
			if strings.Contains(err.Error(), "fixture") || strings.Contains(err.Error(), "isolated") {
				t.Errorf("player reads %q", err)
			}
		})
	}
}

// The browser tests build on the real catalogue.
func TestCreationOptionsBrowserFixture(t *testing.T) {
	const path = "../../../frontend/tests/fixtures/creation-options.json"
	want, err := json.MarshalIndent(CreationOptions(), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if os.Getenv("EDDA_UPDATE_CREATION_FIXTURE") == "1" {
		if err := os.WriteFile(path, want, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("creation options drifted from the browser fixture; review the change, then rerun with EDDA_UPDATE_CREATION_FIXTURE=1")
	}
}

// Nothing a player reads on a new character's sheet calls it a test build.
func TestCreationSheetsReadAsRealCharacters(t *testing.T) {
	wording := regexp.MustCompile(`(?i)isolated|fixture|test character`)
	for _, class := range CreationOptions().Classes {
		build, err := SupportedBuildForChoices(class.ID, class.Background, firstChoices(&class, class.Background))
		if err != nil {
			t.Fatal(err)
		}
		pending, err := build.Stats()
		if err != nil {
			t.Fatal(err)
		}
		hp := build.StartingHP()
		for _, stats := range [][]byte{pending, confirmed(t, build)} {
			sheet, err := Project(stats, 1, hp, hp, 0)
			if err != nil {
				t.Fatal(err)
			}
			sheet.Scope = "" // a machine name
			encoded, err := json.Marshal(sheet)
			if err != nil {
				t.Fatal(err)
			}
			for _, text := range regexp.MustCompile(`"[^"]*"`).FindAllString(string(encoded), -1) {
				if wording.MatchString(text) {
					t.Errorf("%s: %s", class.ID, text)
				}
			}
		}
	}
}
