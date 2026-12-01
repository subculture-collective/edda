package character

import (
	"encoding/json"
	"os"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestViewShowsClassFeatureSupportResistancesAndTheDeclaredSave(t *testing.T) {
	for fixture, tc := range map[string]struct {
		level, hp, xp int
		shows         []string
	}{
		"barbarian7":  {7, 68, 23000, []string{"Danger Sense (supported on /saving-throw; roll other Dexterity saves in the web client)", "Feral Instinct (supported; encounters and their Initiative rolls start in the web client)"}},
		"monk7":       {7, 52, 23000, []string{"Evasion (supported on /saving-throw)"}},
		"barbarian18": {18, 185, 265000, []string{"Rage 6/6", "Rage (entry, extension and ending only, in web client encounters)", "Indomitable Might (supported on Strength checks and saves)", "Brutal Strike (supported in web client encounters; the TUI has none)"}},
	} {
		stats, err := os.ReadFile("../../internal/rules/srd521/testdata/" + fixture + "_features.json")
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := srd521.Project(stats, tc.level, tc.hp, tc.hp, tc.xp)
		if err != nil {
			t.Fatal(err)
		}
		dc := 14
		sheet.SaveDamage = &srd521.PendingSaveDamage{ID: "s1", Ability: "dexterity", DC: &dc, DamageType: "fire", DiceCount: 2, DieSides: 6}
		sheet.Resistances = []srd521.ResistanceSource{{ID: "a", DamageType: "fire", Name: "Ember ward", Origin: "test:origin/a", Ends: "after the test"}}
		record := &game.CharacterRecord{PlayerCharacter: domain.PlayerCharacter{Name: "Fixture", Level: tc.level, HP: tc.hp, MaxHP: tc.hp, Status: "active", Stats: stats}, RulesVersion: "srd-5.2.1", Sheet: sheet}
		assertShows(t, screen(record), append(tc.shows, "Dexterity save against DC 14 for half of 2d6 Fire damage is waiting", "Fire: Ember ward (ends: after the test)", "Origin: test:origin/a")...)
		sheet.SaveDamage.DC = nil
		assertShows(t, screen(record), "against a DC you don't know")
		sheet.SaveDamage = &srd521.PendingSaveDamage{ID: "s1"}
		assertShows(t, screen(record), "shows why it requires adjudication")
	}
}

func TestViewShowsClassResourcesAndWhatIsPlayable(t *testing.T) {
	for name, tc := range map[string]struct {
		class         string
		level, hp, xp int
		shows         []string
	}{
		"fighter17": {"fighter", 17, 140, 225000, []string{"Second Wind 4/4", "Action Surge 2/2", "Indomitable 3/3", "Second Wind (supported in web client encounters; the TUI has none)", "Extra Attack (supported in web client encounters; the TUI has none)", "Indomitable (supported on a declared save in the web client only)"}},
		"bard5":     {"bard", 5, 38, 6500, []string{"Bardic Inspiration (d8) 3/3", "Level 1 spell slots 4/4", "Level 3 spell slots 2/2", "Bardic Inspiration (give a die; Bonus Action) (web client only; the TUI has no command)", "Font of Inspiration (slot for a use; no action) (web client only; the TUI has no command)"}},
		"cleric3":   {"cleric", 3, 24, 900, []string{"Level 2 spell slots 2/2"}},
		"druid6":    {"druid", 6, 45, 14000, []string{"Wild Shape 3/3", "Wild Shape (capacity and recovery only) (read only)"}},
	} {
		stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
			"class": tc.class, "fighting_style": "", "skills": []string{"athletics"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": tc.level,
			"abilities": map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 12, "charisma": 16},
			"features":  map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14},
		}})
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := srd521.Project(stats, tc.level, tc.hp, tc.hp, tc.xp)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		record := &game.CharacterRecord{PlayerCharacter: domain.PlayerCharacter{Name: "Fixture", Level: tc.level, HP: tc.hp, MaxHP: tc.hp, Status: "active", Stats: stats}, RulesVersion: "srd-5.2.1", Sheet: sheet}
		assertShows(t, screen(record), tc.shows...)
	}
}
