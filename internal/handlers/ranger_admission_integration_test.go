//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func admittedRanger(t *testing.T) (*classTable, srd521.RangerAdmission) {
	t.Helper()
	history := []srd521.LanguageStep{{Language: "Dwarvish"}, {Language: "Elvish"}}
	languages, complete, err := srd521.CreationLanguages(history)
	if err != nil || !complete {
		t.Fatal(err, complete)
	}
	origin := srd521.OriginRecord{Version: "5.2.1", Background: "soldier", Alignment: "Neutral", Method: "standard", Assigned: []int{15, 14, 13, 12, 10, 8}, Adjustment: map[string]int{"strength": 2, "dexterity": 1}, History: history, Languages: languages}
	scores, err := origin.FinalScores()
	if err != nil {
		t.Fatal(err)
	}
	admission := srd521.RangerAdmission{
		Origin:    srd521.ClassOrigin{Class: "ranger", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"perception", "stealth", "survival"}},
		Spells:    rangerPrepared(1, 2),
		Masteries: srd521.RangerMasteryWeapons()[:2],
	}
	provenance, err := srd521.PreviewClassOrigin(admission.Origin)
	if err != nil {
		t.Fatal(err)
	}
	skills := make([]string, 0, len(provenance.Skills))
	for _, skill := range provenance.Skills {
		skills = append(skills, skill.Skill)
	}
	return newClassTable(t, "creation_choice.json", 1, 11, 0, func(b map[string]any) {
		b["class"], b["abilities"], b["skills"], b["armor"], b["shield"], b["hit_dice"] = "ranger", scores, skills, "none", false, 1
		f := b["creation_choices"].(map[string]any)
		f["origin"], f["ranger_admission"] = origin, admission
	}), admission
}

// #984 and #1015: level 1 confirms two prepared spells, two Weapon Mastery
// kinds and Favored Enemy.
func TestIntegrationRangerLevelOneAdmission(t *testing.T) {
	c, admission := admittedRanger(t)
	intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}
	before := campaignSnapshot(t, c.campaign)
	preview := c.prepare(intent)
	if !preview.Available || campaignSnapshot(t, c.campaign) != before || !strings.Contains(strings.Join(preview.Options, " "), "Ranger level 1") {
		t.Fatalf("preview=%+v", preview)
	}
	receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
	if !strings.Contains(receipt.Reason, "Ranger level 1 admission") {
		t.Fatalf("receipt=%+v", receipt)
	}
	sheet := c.sheet()
	if sheet.MaxHP.Value != 11 || !slices.ContainsFunc(sheet.Resources, func(r srd521.Resource) bool { return r.ID == srd521.FeatureFavoredEnemy && r.Maximum == 2 }) || sheet.Spellcasting == nil || len(sheet.Spellcasting.Spells) < 3 {
		t.Fatalf("sheet=%+v", sheet)
	}
	var mastery []string
	c.must(testPool.QueryRow(t.Context(), `SELECT stats#>'{srd521_creation,weapon_mastery}' FROM player_characters WHERE id=$1`, c.actor).Scan(&mastery))
	if !slices.Equal(mastery, admission.Masteries) {
		t.Fatalf("mastery=%v", mastery)
	}
}

func TestIntegrationRangerAdmissionRefusesAMalformedChoice(t *testing.T) {
	for name, path := range map[string][2]string{
		"one spell":        {"spells", `["cure-wounds"]`},
		"the same spell":   {"spells", `["cure-wounds","cure-wounds"]`},
		"Hunter's Mark":    {"spells", `["cure-wounds","hunters-mark"]`},
		"off the list":     {"spells", `["cure-wounds","bless"]`},
		"level 2 spell":    {"spells", `["cure-wounds","pass-without-trace"]`},
		"one mastery":      {"masteries", `["longbow"]`},
		"unplayed mastery": {"masteries", `["longbow","net"]`},
		"repeated mastery": {"masteries", `["longbow","longbow"]`},
	} {
		t.Run(name, func(t *testing.T) {
			c, _ := admittedRanger(t)
			c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521','creation_choices','ranger_admission',$2],$3::jsonb) WHERE id=$1`, c.actor, path[0], path[1])
			if c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}).Available {
				t.Fatal("offered a malformed Ranger admission")
			}
		})
	}
}
