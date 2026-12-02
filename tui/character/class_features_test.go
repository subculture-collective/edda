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
		"warlock11": {"warlock", 11, 80, 85000, []string{"Pact Magic slots (level 5) 3/3", "Magical Cunning (once per Long Rest) 1/1", "Magical Cunning (1-minute rite; once per Long Rest) (web client only; the TUI has no command)", "Eldritch Invocations (chosen invocations are listed below) (read only)", "Mystic Arcanum (one spell of each level 6 to 9 without a slot, once per Long Rest) (read only)"}},
		"paladin11": {"paladin", 11, 92, 85000, []string{"Lay On Hands (pool) 55/55", "Lay On Hands (Bonus Action; touch) (supported in web client encounters; the TUI has none)", "Extra Attack (supported in web client encounters; the TUI has none)", "Aura of Protection (saving throws) (supported on your saving throws)", "Radiant Strikes (+1d8 Radiant) (supported in web client encounters; the TUI has none)"}},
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

func TestViewShowsTheWizardSpellbookAndSorcererResources(t *testing.T) {
	for name, tc := range map[string]struct {
		class    string
		features map[string]any
		shows    []string
	}{
		"wizard3": {"wizard", map[string]any{"subclass": "evoker", "spellbook": map[string]any{"cantrips": []string{"acid-splash", "chill-touch", "light"}, "book": []string{"magic-missile", "shield", "thunderwave"}, "prepared": []string{"shield"}, "savant": []string{"magic-missile", "thunderwave"}, "appearance": "ash-grey cover", "material": "oiled leather"}}, []string{
			"Spellbook", "Tiny spellbook, 3 lb, 100 pages. Only you or an Identify reader can read it.", "Appearance: ash-grey cover · Material: oiled leather", "Cantrips: acid-splash, chill-touch, light", "Book: magic-missile, shield, thunderwave", "Prepared (1 of 6): shield", "Evocation Savant (added free): magic-missile, thunderwave", "Casting these spells is not playable yet.", "Level 2 spell slots 2/2", "Evoker (read only)", "Evocation Savant (read only)",
		}},
		"sorcerer3": {"sorcerer", map[string]any{"subclass": "draconic-sorcery"}, []string{
			"Sorcery Points 3/3", "Innate Sorcery 2/2", "Level 2 spell slots 2/2", "Innate Sorcery (Bonus Action; 1 minute) (supported in web client encounters; the TUI has none)", "Font of Magic (Sorcery Points; Flexible Casting) (web client only; the TUI has no command)", "Draconic Resilience (read only)",
		}},
	} {
		features := map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14}
		for key, value := range tc.features {
			features[key] = value
		}
		stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
			"class": tc.class, "fighting_style": "", "skills": []string{"arcana"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": 3,
			"abilities": map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 12, "charisma": 16},
			"features":  features,
		}})
		if err != nil {
			t.Fatal(err)
		}
		sheet, err := srd521.Project(stats, 3, 20, 20, 900)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		record := &game.CharacterRecord{PlayerCharacter: domain.PlayerCharacter{Name: "Fixture", Level: 3, HP: 20, MaxHP: 20, Status: "active", Stats: stats}, RulesVersion: "srd-5.2.1", Sheet: sheet}
		assertShows(t, screen(record), tc.shows...)
	}
}

func TestViewShowsWhereTheRogueFeaturesArePlayed(t *testing.T) {
	stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
		"class": "rogue", "fighting_style": "", "skills": []string{"stealth"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": 20,
		"abilities": map[string]int{"strength": 10, "dexterity": 16, "constitution": 14, "intelligence": 10, "wisdom": 12, "charisma": 10},
		"features":  map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14},
	}})
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := srd521.Project(stats, 20, 143, 143, 355000)
	if err != nil {
		t.Fatal(err)
	}
	record := &game.CharacterRecord{PlayerCharacter: domain.PlayerCharacter{Name: "Fixture", Level: 20, HP: 143, MaxHP: 143, Status: "active", Stats: stats}, RulesVersion: "srd-5.2.1", Sheet: sheet}
	assertShows(t, screen(record),
		"Sneak Attack (10d6, once per turn; Finesse or Ranged weapon) (supported in web client",
		"Steady Aim (Bonus Action; no movement this turn) (supported in web client encounters; the TUI",
		"Evasion (supported on /saving-throw)",
		"Slippery Mind (Wisdom and Charisma saving throw proficiency) (supported)",
		"Stroke of Luck 1/1",
		"Stroke of Luck (a failed declared saving throw's d20 counts as 20) (supported on a declared",
	)
}

func TestViewShowsGiftOfTheProtectorsAndTheDepths(t *testing.T) {
	features := map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14, "invocations": []string{"pact-of-the-tome:fire-bolt,guidance,light+detect-magic,alarm", "gift-of-the-protectors", "gift-of-the-depths"}}
	stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
		"class": "warlock", "fighting_style": "", "skills": []string{"arcana"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": 9,
		"abilities": map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 12, "charisma": 16},
		"features":  features,
	}})
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := srd521.Project(stats, 9, 66, 66, 48000)
	if err != nil {
		t.Fatal(err)
	}
	record := &game.CharacterRecord{PlayerCharacter: domain.PlayerCharacter{Name: "Fixture", Level: 9, HP: 66, MaxHP: 66, Status: "active", Stats: stats}, RulesVersion: "srd-5.2.1", Sheet: sheet}
	assertShows(t, screen(record), "holds up to 3 names", "names are written in the web client", "Gift of the Depths (breathe underwater;")
}
