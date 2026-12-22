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

func admittedBard(t *testing.T) *classTable {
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
	admission := srd521.BardAdmission{Origin: srd521.ClassOrigin{Class: "bard", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"deception", "performance", "persuasion"}}, Instruments: []string{"lute", "lyre", "viol"}, Instrument: "flute", Spells: []string{"mending", "prestidigitation", "charm-person", "cure-wounds", "detect-magic", "heroism"}}
	provenance, err := srd521.PreviewClassOrigin(admission.Origin)
	if err != nil {
		t.Fatal(err)
	}
	skills := make([]string, 0, len(provenance.Skills))
	for _, skill := range provenance.Skills {
		skills = append(skills, skill.Skill)
	}
	return newClassTable(t, "creation_choice.json", 1, 9, 0, func(b map[string]any) {
		b["class"], b["abilities"], b["skills"], b["armor"], b["shield"], b["hit_dice"] = "bard", scores, skills, "none", false, 1
		f := b["creation_choices"].(map[string]any)
		f["origin"], f["tool"], f["bard_admission"] = origin, admission.Instrument, admission
	})
}

func TestIntegrationBardLevelOneAdmission(t *testing.T) {
	for _, entry := range []string{"a", "b"} {
		t.Run("package-"+entry, func(t *testing.T) {
			c := admittedBard(t)
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: entry}
			before := campaignSnapshot(t, c.campaign)
			preview := c.prepare(intent)
			if !preview.Available || campaignSnapshot(t, c.campaign) != before || !strings.Contains(strings.Join(preview.Options, " "), "Bard level 1") {
				t.Fatalf("preview=%+v", preview)
			}
			receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
			if !strings.Contains(receipt.Reason, "Bard level 1 confirmed") {
				t.Fatalf("receipt=%+v", receipt)
			}
			sheet := c.sheet()
			if srd521.WeaponAttackerClass(sheet) != "bard" || sheet.MaxHP.Value != 9 || !srd521.HasFeature(sheet, srd521.FeatureBardicInspiration) || sheet.Spellcasting == nil || len(sheet.Spellcasting.Spells) != 6 {
				t.Fatalf("sheet=%+v", sheet)
			}
			var record struct {
				Instruments, Spells []string
				Instrument          string
			}
			c.must(testPool.QueryRow(t.Context(), `SELECT stats->'srd521_bard_admission' FROM player_characters WHERE id=$1`, c.actor).Scan(&record))
			if !slices.Equal(record.Instruments, []string{"lute", "lyre", "viol"}) || record.Instrument != "flute" || !slices.Equal(record.Spells, admissionSpells()) {
				t.Fatalf("record=%+v", record)
			}
		})
	}
}

func admissionSpells() []string {
	return []string{"mending", "prestidigitation", "charm-person", "cure-wounds", "detect-magic", "heroism"}
}

func TestIntegrationBardAdmissionRefusesChangedOrReplayedChoice(t *testing.T) {
	c := admittedBard(t)
	concurrentCreation(t, c)
	for name, update := range map[string]string{
		"duplicate instrument": `jsonb_set(stats,'{srd521,creation_choices,bard_admission,instruments}','["lute","lute","viol"]'::jsonb)`,
		"wrong spell count":    `jsonb_set(stats,'{srd521,creation_choices,bard_admission,spells}','["mending","prestidigitation","charm-person"]'::jsonb)`,
	} {
		t.Run(name, func(t *testing.T) {
			c := admittedBard(t)
			c.exec(`UPDATE player_characters SET stats=`+update+` WHERE id=$1`, c.actor)
			if c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}).Available {
				t.Fatal("offered malformed Bard admission")
			}
		})
	}
	c = admittedBard(t)
	request := c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil)
	request.Intent.ActorID = uuid.New()
	c.refused(request, engine.ErrActionRefresh)
	confirmChoiceOnce(t, c, game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}, [2]string{"items", "INSERT"})
	if c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}).Available {
		t.Fatal("replayed Bard admission")
	}
}
