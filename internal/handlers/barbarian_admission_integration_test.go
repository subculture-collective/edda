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

func admittedBarbarian(t *testing.T) *classTable {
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
	admission := srd521.BarbarianAdmission{Origin: srd521.BarbarianOrigin{Class: "barbarian", Species: "human", Background: "soldier", SpeciesSkill: "perception", ClassSkills: []string{"animal-handling", "survival"}}, Masteries: []string{"Greataxe", "Handaxe"}}
	provenance, err := srd521.PreviewBarbarianOrigin(admission.Origin)
	if err != nil {
		t.Fatal(err)
	}
	skills := make([]string, 0, len(provenance.Skills))
	for _, skill := range provenance.Skills {
		skills = append(skills, skill.Skill)
	}
	return newClassTable(t, "creation_choice.json", 1, 13, 0, func(b map[string]any) {
		b["class"], b["abilities"], b["skills"], b["armor"], b["shield"], b["hit_dice"] = "barbarian", scores, skills, "none", false, 1
		f := b["creation_choices"].(map[string]any)
		f["origin"], f["barbarian_admission"] = origin, admission
	})
}

func TestIntegrationBarbarianLevelOneAdmission(t *testing.T) {
	for _, entry := range []string{"a", "b"} {
		t.Run("package-"+entry, func(t *testing.T) {
			c := admittedBarbarian(t)
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: entry}
			preview := c.prepare(intent)
			if !preview.Available || !strings.Contains(strings.Join(preview.Options, " "), "starting equipment") || !strings.Contains(strings.Join(preview.Options, " "), "Weapon Mastery for Greataxe and Handaxe") {
				t.Fatalf("preview=%+v", preview)
			}
			receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
			if !strings.Contains(receipt.Reason, "Barbarian level 1 admission") {
				t.Fatalf("receipt=%+v", receipt)
			}
			sheet := c.sheet()
			if sheet.MaxHP.Value != 13 || sheet.HP.Value != 13 || !srd521.HasFeature(sheet, srd521.FeatureRage) || !srd521.HasFeature(sheet, "weapon-mastery") {
				t.Fatalf("sheet=%+v", sheet)
			}
			var record struct {
				Origin    srd521.OriginRecord `json:"origin"`
				Class     srd521.ClassOrigin  `json:"class"`
				Masteries []string            `json:"masteries"`
			}
			c.must(testPool.QueryRow(t.Context(), `SELECT stats->'srd521_barbarian_admission' FROM player_characters WHERE id=$1`, c.actor).Scan(&record))
			if record.Origin.Background != "soldier" || record.Class.Class != "barbarian" || !slices.Equal(record.Masteries, []string{"Greataxe", "Handaxe"}) {
				t.Fatal("Barbarian admission lost its origin, class or mastery record")
			}
		})
	}
}

func TestIntegrationBarbarianAdmissionConcurrentAndRefused(t *testing.T) {
	c := admittedBarbarian(t)
	concurrentCreation(t, c)

	for name, update := range map[string]string{
		"missing mastery": `jsonb_set(stats,'{srd521,creation_choices,barbarian_admission,masteries}','["Greataxe"]'::jsonb)`,
		"stale HP":        `stats`,
		"stale XP":        `stats`,
		"stale hit die":   `jsonb_set(stats,'{srd521,hit_dice}','2'::jsonb)`,
	} {
		t.Run(name, func(t *testing.T) {
			c := admittedBarbarian(t)
			switch name {
			case "stale HP":
				c.exec(`UPDATE player_characters SET hp=12 WHERE id=$1`, c.actor)
			case "stale XP":
				c.exec(`UPDATE player_characters SET experience=1 WHERE id=$1`, c.actor)
			default:
				c.exec(`UPDATE player_characters SET stats=`+update+` WHERE id=$1`, c.actor)
			}
			preview := c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"})
			if preview.Available {
				t.Fatalf("offered %s: %+v", name, preview)
			}
		})
	}

	// A valid preview never authorizes a changed actor or changed admission.
	c = admittedBarbarian(t)
	request := c.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil)
	request.Intent.ActorID = uuid.New()
	c.refused(request, engine.ErrActionRefresh)
}

func admittedFighter(t *testing.T) *classTable {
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
	admission := srd521.FighterAdmission{Origin: srd521.ClassOrigin{Class: "fighter", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"acrobatics", "perception"}}, Style: "defense", Masteries: []string{"Greataxe", "Handaxe", "Longsword"}}
	provenance, err := srd521.PreviewClassOrigin(admission.Origin)
	if err != nil {
		t.Fatal(err)
	}
	skills := make([]string, 0, len(provenance.Skills))
	for _, skill := range provenance.Skills {
		skills = append(skills, skill.Skill)
	}
	return newClassTable(t, "creation_choice.json", 1, 11, 0, func(b map[string]any) {
		b["class"], b["abilities"], b["skills"], b["armor"], b["shield"], b["hit_dice"] = "fighter", scores, skills, "none", false, 1
		f := b["creation_choices"].(map[string]any)
		f["origin"], f["fighter_admission"] = origin, admission
	})
}

func TestIntegrationFighterLevelOneAdmission(t *testing.T) {
	for _, entry := range []string{"a", "b", "c"} {
		t.Run("package-"+entry, func(t *testing.T) {
			c := admittedFighter(t)
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: entry}
			preview := c.prepare(intent)
			if !preview.Available || !strings.Contains(strings.Join(preview.Options, " "), "Fighter level 1") || !strings.Contains(strings.Join(preview.Options, " "), "Weapon Mastery") || !strings.Contains(strings.Join(preview.Options, " "), "Greataxe") || !strings.Contains(strings.Join(preview.Options, " "), "Longsword") {
				t.Fatalf("preview=%+v", preview)
			}
			receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
			if !strings.Contains(receipt.Reason, "Fighter level 1 admission") {
				t.Fatalf("receipt=%+v", receipt)
			}
			sheet := c.sheet()
			if sheet.MaxHP.Value != 11 || sheet.HP.Value != 11 || !srd521.HasFeature(sheet, "weapon-mastery") || !srd521.HasFeature(sheet, "second-wind") {
				t.Fatalf("sheet=%+v", sheet)
			}
			var equipped int
			c.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM items WHERE player_character_id=$1 AND equipped`, c.actor).Scan(&equipped))
			if equipped != 0 {
				t.Fatal("admission auto-equipped starting gear")
			}
			c.exec(`UPDATE player_characters SET experience=300 WHERE id=$1`, c.actor)
			c.confirm(c.request(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed+archery"}, uuid.Nil))
			advanced := c.sheet()
			if advanced.MaxHP.Value != 18 || !srd521.HasFeat(advanced, "archery") || srd521.HasFeat(advanced, "defense") {
				t.Fatal("admitted Fighter did not advance with the selected style")
			}
			var record struct {
				Origin    srd521.OriginRecord `json:"origin"`
				Class     srd521.ClassOrigin  `json:"class"`
				Style     string              `json:"style"`
				Masteries []string            `json:"masteries"`
			}
			c.must(testPool.QueryRow(t.Context(), `SELECT stats->'srd521_fighter_admission' FROM player_characters WHERE id=$1`, c.actor).Scan(&record))
			if record.Origin.Background != "soldier" || record.Class.Class != "fighter" || record.Style != "defense" || !slices.Equal(record.Masteries, []string{"Greataxe", "Handaxe", "Longsword"}) {
				t.Fatal("Fighter admission lost its origin, class, style or mastery record")
			}
		})
	}
}
