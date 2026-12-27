//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func admittedWizard(t *testing.T) *classTable {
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
	admission := srd521.WizardAdmission{Origin: srd521.ClassOrigin{Class: "wizard", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"arcana", "history"}}, Cantrips: []string{srd521.FireBoltSpell, srd521.RayOfFrostSpell, srd521.ShockingGraspSpell}, Book: slices.Clone(srd521.WizardBookRecommendations), Prepared: slices.Clone(srd521.WizardBookRecommendations[:srd521.WizardPreparedCount(1)])}
	provenance, err := srd521.PreviewClassOrigin(admission.Origin)
	if err != nil {
		t.Fatal(err)
	}
	skills := make([]string, 0, len(provenance.Skills))
	for _, skill := range provenance.Skills {
		skills = append(skills, skill.Skill)
	}
	c := newClassTable(t, "creation_choice.json", 1, 7, 0, func(b map[string]any) {
		b["class"], b["abilities"], b["skills"], b["armor"], b["shield"], b["hit_dice"] = "wizard", scores, skills, "none", false, 1
		f := b["creation_choices"].(map[string]any)
		f["origin"] = origin
		f["wizard_admission"] = admission
	})
	if sheet := c.sheet(); len(sheet.CreationChoices) == 0 {
		t.Fatal("Wizard admission has no starting-equipment choices")
	}
	return c
}

func TestIntegrationWizardLevelOneAdmission(t *testing.T) {
	for _, entry := range []string{"a", "b"} {
		t.Run("package-"+entry, func(t *testing.T) {
			c := admittedWizard(t)
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: entry}
			preview := c.prepare(intent)
			if !preview.Available || !strings.Contains(strings.Join(preview.Options, " "), "Wizard level 1") {
				t.Fatalf("preview=%+v", preview)
			}
			receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
			if !strings.Contains(receipt.Reason, "Wizard level 1 confirmed") {
				t.Fatalf("receipt=%+v", receipt)
			}
			sheet := c.sheet()
			if srd521.WeaponAttackerClass(sheet) != "wizard" || sheet.MaxHP.Value != 7 || !srd521.HasFeature(sheet, srd521.ResourceArcaneRecovery) || sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "intelligence" || sheet.Spellbook == nil || len(sheet.Spellbook.Book) != srd521.InitialBookSize || len(sheet.Spellbook.Prepared) != srd521.WizardPreparedCount(1) {
				t.Fatalf("sheet=%+v", sheet)
			}
			c.trainedOnly("wizard", []string{"intelligence", "wisdom"}, []string{"arcana", "history", "insight", "athletics", "intimidation"})
			var record struct {
				Book     []string
				Prepared []string
			}
			c.must(testPool.QueryRow(t.Context(), `SELECT stats->'srd521_wizard_admission' FROM player_characters WHERE id=$1`, c.actor).Scan(&record))
			if !slices.Equal(record.Book, srd521.WizardBookRecommendations) || !slices.Equal(record.Prepared, srd521.WizardBookRecommendations[:srd521.WizardPreparedCount(1)]) {
				t.Fatalf("record=%+v", record)
			}
			if entry == "a" {
				var owner string
				c.must(testPool.QueryRow(t.Context(), `SELECT properties->>'srd521_wizard_owner' FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'='spellbook'`, c.actor).Scan(&owner))
				if owner != c.actor.String() {
					t.Fatalf("spellbook owner=%q actor=%q", owner, c.actor)
				}
			}
		})
	}
}

func TestIntegrationWizardAdmissionRefusesChangedChoice(t *testing.T) {
	c := admittedWizard(t)
	c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,creation_choices,wizard_admission,prepared}','["detect-magic","detect-magic","mage-armor","magic-missile"]'::jsonb) WHERE id=$1`, c.actor)
	if c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}).Available {
		t.Fatal("offered malformed Wizard admission")
	}
}
