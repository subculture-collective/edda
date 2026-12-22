package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// #988, #1004: a Ranger takes one Fighting Style feat or two Wisdom Druid
// cantrips, and replaces one cantrip with each Ranger level.
func TestRangerStyleAndDruidicWarriorCantrips(t *testing.T) {
	load := func(stats []byte, level, maxHP, xp int) (*Build, *CharacterSheet) {
		t.Helper()
		sheet, err := Project(stats, level, maxHP, maxHP, xp)
		if err != nil {
			t.Fatal(err)
		}
		var envelope struct {
			Build Build `json:"srd521"`
		}
		if err := json.Unmarshal(stats, &envelope); err != nil {
			t.Fatal(err)
		}
		return &envelope.Build, sheet
	}
	b, sheet := load(rangerCohortStats(`["cure-wounds"]`, "[4,2,0,0,0,0,0,0,0]", false), 5, 44, 6500)
	if len(sheet.CreationChoices) != 5 {
		t.Fatalf("open choices: %+v", sheet.CreationChoices)
	}
	for _, choice := range sheet.CreationChoices {
		if _, _, err := ResolveRangerStyle(b, sheet, choice.EntryID); err != nil {
			t.Errorf("listed %s refused: %v", choice.EntryID, err)
		}
	}
	receipt, next, err := ResolveRangerStyle(b, sheet, "ranger-style/druidic-warrior/guidance/starry-wisp")
	if err != nil || !next.DruidicWarrior || next.FightingStyle != "druidic-warrior" || next.CantripReplacedAt != 5 || !slices.Equal(next.Spells, []string{"cure-wounds", "guidance", "starry-wisp"}) || receipt.ClassLevel != 5 {
		t.Fatalf("%+v %+v %v", receipt, next, err)
	}
	if b.Casting.SpellCohort.DruidicWarrior || len(b.Casting.SpellCohort.Spells) != 1 {
		t.Fatal("preview changed the build")
	}
	for name, entry := range map[string]string{
		"one cantrip":            "ranger-style/druidic-warrior/guidance",
		"three cantrips":         "ranger-style/druidic-warrior/guidance/starry-wisp/mending",
		"same twice":             "ranger-style/druidic-warrior/guidance/guidance",
		"Cleric cantrip":         "ranger-style/druidic-warrior/guidance/sacred-flame",
		"leveled spell":          "ranger-style/druidic-warrior/guidance/entangle",
		"not a style feat":       "ranger-style/alert",
		"two options":            "ranger-style/defense/archery",
		"swap before the choice": "ranger-style/swap-cantrip/guidance/mending",
		"Paladin entry":          "paladin-style/defense",
	} {
		if _, _, err := ResolveRangerStyle(b, sheet, entry); err == nil {
			t.Errorf("%s accepted", name)
		}
	}

	chosen := func(level, maxHP, xp, replacedAt int) (*Build, *CharacterSheet) {
		t.Helper()
		stats := rangerCohortStats(`["cure-wounds","guidance","starry-wisp"]`, "[4,2,0,0,0,0,0,0,0]", true)
		stats = []byte(strings.Replace(string(stats), `"druidic_warrior":true,`, fmt.Sprintf(`"druidic_warrior":true,"fighting_style":"druidic-warrior","cantrip_replaced_at":%d,`, replacedAt), 1))
		return load(stats, level, maxHP, xp)
	}
	b, sheet = chosen(5, 44, 6500, 5)
	if sheet.Spellcasting.Ability != "wisdom" || spellNamed(sheet, "guidance") == nil || spellNamed(sheet, "starry-wisp") == nil || len(sheet.CreationChoices) != 0 {
		t.Fatalf("saved: %+v", sheet.Spellcasting)
	}
	if _, _, err := ResolveRangerStyle(b, sheet, "ranger-style/swap-cantrip/guidance/mending"); err == nil {
		t.Error("swap without a new Ranger level accepted")
	}
	if _, _, err := ResolveRangerStyle(b, sheet, "ranger-style/defense"); err == nil {
		t.Error("second style accepted")
	}
	b, sheet = chosen(6, 52, 14000, 5)
	_, next, err = ResolveRangerStyle(b, sheet, "ranger-style/swap-cantrip/guidance/mending")
	if err != nil || next.CantripReplacedAt != 6 || !slices.Equal(next.Spells, []string{"cure-wounds", "mending", "starry-wisp"}) {
		t.Fatalf("swap: %+v %v", next, err)
	}
	for name, entry := range map[string]string{
		"not known":    "ranger-style/swap-cantrip/mending/resistance",
		"already held": "ranger-style/swap-cantrip/guidance/starry-wisp",
		"not Druid":    "ranger-style/swap-cantrip/guidance/sacred-flame",
		"two swaps":    "ranger-style/swap-cantrip/guidance/mending/starry-wisp/resistance",
		"Ranger spell": "ranger-style/swap-cantrip/cure-wounds/mending",
	} {
		if _, _, err := ResolveRangerStyle(b, sheet, entry); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// Three saved cantrips are not a Druidic Warrior.
	bad := rangerCohortStats(`["guidance","starry-wisp","mending"]`, "[4,2,0,0,0,0,0,0,0]", true)
	bad = []byte(strings.Replace(string(bad), `"druidic_warrior":true,`, `"druidic_warrior":true,"fighting_style":"druidic-warrior","cantrip_replaced_at":5,`, 1))
	if _, err := Project(bad, 5, 44, 44, 6500); err == nil {
		t.Error("three cantrips accepted")
	}

	// A feat style applies to the Ranger.
	stats := rangerCohortStats(`["cure-wounds"]`, "[4,2,0,0,0,0,0,0,0]", false)
	stats = []byte(strings.Replace(string(stats), `"druidic_warrior":false,`, `"druidic_warrior":false,"fighting_style":"archery",`, 1))
	_, sheet = load(stats, 5, 44, 6500)
	if !HasFeat(sheet, "archery") || HasFeat(sheet, "defense") {
		t.Fatalf("feats: %+v", sheet.Capabilities)
	}
	// Level 1 has no choice.
	level1 := rangerCohortStats(`["cure-wounds"]`, "[2,0,0,0,0,0,0,0,0]", false)
	level1 = []byte(strings.Replace(string(level1), `"hit_dice":5`, `"hit_dice":1`, 1))
	b, sheet = load(level1, 1, 12, 0)
	if _, _, err := ResolveRangerStyle(b, sheet, "ranger-style/defense"); err == nil || len(sheet.CreationChoices) != 0 {
		t.Error("level 1 choice accepted")
	}
}
