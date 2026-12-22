//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func admittedSorcerer(t *testing.T) *classTable {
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
	admission := srd521.SorcererAdmission{Origin: srd521.ClassOrigin{Class: "sorcerer", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"arcana", "persuasion"}}, Spells: sorcererAdmissionSpells()}
	provenance, err := srd521.PreviewClassOrigin(admission.Origin)
	if err != nil {
		t.Fatal(err)
	}
	skills := make([]string, 0, len(provenance.Skills))
	for _, skill := range provenance.Skills {
		skills = append(skills, skill.Skill)
	}
	return newClassTable(t, "creation_choice.json", 1, 7, 0, func(b map[string]any) {
		b["class"], b["abilities"], b["skills"], b["armor"], b["shield"], b["hit_dice"] = "sorcerer", scores, skills, "none", false, 1
		f := b["creation_choices"].(map[string]any)
		f["origin"], f["sorcerer_admission"] = origin, admission
	})
}

func sorcererAdmissionSpells() []string {
	return []string{srd521.FireBoltSpell, srd521.RayOfFrostSpell, srd521.ShockingGraspSpell, srd521.AcidSplashSpell, srd521.CharmPersonSpell, srd521.ShieldSpell}
}

func TestIntegrationSorcererLevelOneAdmission(t *testing.T) {
	for _, entry := range []string{"a", "b"} {
		t.Run("package-"+entry, func(t *testing.T) {
			c := admittedSorcerer(t)
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: entry}
			before := campaignSnapshot(t, c.campaign)
			preview := c.prepare(intent)
			if !preview.Available || campaignSnapshot(t, c.campaign) != before || !strings.Contains(strings.Join(preview.Options, " "), "Sorcerer level 1") {
				t.Fatalf("preview=%+v", preview)
			}
			receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
			if !strings.Contains(receipt.Reason, "Sorcerer level 1 confirmed") {
				t.Fatalf("receipt=%+v", receipt)
			}
			sheet := c.sheet()
			if srd521.WeaponAttackerClass(sheet) != "sorcerer" || sheet.MaxHP.Value != 7 || !srd521.HasFeature(sheet, srd521.FeatureInnateSorcery) || sheet.Spellcasting == nil || len(sheet.Spellcasting.Spells) != 6 {
				t.Fatalf("sheet=%+v", sheet)
			}
			var record struct{ Spells []string }
			c.must(testPool.QueryRow(t.Context(), `SELECT stats->'srd521_sorcerer_admission' FROM player_characters WHERE id=$1`, c.actor).Scan(&record))
			if !slices.Equal(record.Spells, sorcererAdmissionSpells()) {
				t.Fatalf("record=%+v", record)
			}
		})
	}
}

func TestIntegrationSorcererAdmissionRefusesChangedOrReplayedChoice(t *testing.T) {
	c := admittedSorcerer(t)
	concurrentCreation(t, c)
	for name, update := range map[string]string{
		"duplicate spell":   `jsonb_set(stats,'{srd521,creation_choices,sorcerer_admission,spells}','["fire-bolt","fire-bolt","ray-of-frost","shocking-grasp","acid-splash","charm-person"]'::jsonb)`,
		"wrong spell count": `jsonb_set(stats,'{srd521,creation_choices,sorcerer_admission,spells}','["fire-bolt","ray-of-frost","shocking-grasp","acid-splash","charm-person"]'::jsonb)`,
	} {
		t.Run(name, func(t *testing.T) {
			c := admittedSorcerer(t)
			c.exec(`UPDATE player_characters SET stats=`+update+` WHERE id=$1`, c.actor)
			if c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}).Available {
				t.Fatal("offered malformed Sorcerer admission")
			}
		})
	}
	c = admittedSorcerer(t)
	request := c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil)
	request.Intent.ActorID = uuid.New()
	c.refused(request, engine.ErrActionRefresh)
	confirmChoiceOnce(t, c, game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}, [2]string{"items", "INSERT"})
	if c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}).Available {
		t.Fatal("replayed Sorcerer admission")
	}
}
