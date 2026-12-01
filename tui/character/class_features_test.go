package character

import (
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
		"barbarian18": {18, 185, 265000, []string{"Rage 6/6", "Rage (entry, extension and ending only, in web client encounters)", "Indomitable Might (supported on Strength checks and saves)"}},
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
