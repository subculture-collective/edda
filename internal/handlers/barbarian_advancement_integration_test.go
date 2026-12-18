//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// barbarianAdvanceTable is the isolated, already-entitled Barbarian before an
// adjacent row is confirmed. The next row's required choices are deliberately
// stored before preview, so confirmation owns the one durable transition.
func barbarianAdvanceTable(t *testing.T, level, xp int) *featureTable {
	t.Helper()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	choices := barbarianAdvanceChoices(level + 1)
	features := map[string]any{
		"profile":              srd521.FeatureFixtureProfile,
		"isolated_entitlement": true,
		"armor_class":          14,
		"rage_spent":           1,
		"barbarian_choices":    choices,
	}
	if level >= 3 {
		features["subclass"] = srd521.Berserker
	}
	skills := []string{"athletics", "intimidation"}
	if level >= 3 {
		skills = append(skills, "survival")
	}
	stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
		"class": "barbarian", "fighting_style": "", "skills": skills,
		"armor": "none", "shield": false, "second_wind": 0, "hit_dice": level,
		"abilities": map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 12, "charisma": 10},
		"features":  features,
	}, "custom": map[string]int{"keep": 7}})
	f.must(err)
	maxHP := 14 + (level-1)*9
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=1,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, string(stats), maxHP, level, xp)
	return f
}

func barbarianAdvanceChoices(level int) map[string]any {
	masteries := []string{"Greataxe", "Handaxe"}
	if level >= 4 {
		masteries = append(masteries, "Spear")
	}
	if level >= 10 {
		masteries = append(masteries, "Maul")
	}
	choices := map[string]any{"masteries": masteries}
	if level >= 3 {
		choices["primal_skill"] = "survival"
	}
	if level == 3 {
		choices["berserker"] = true
	}
	return choices
}

func barbarianRageMaximum(level int) int {
	switch {
	case level >= 17:
		return 6
	case level >= 12:
		return 5
	case level >= 6:
		return 4
	case level >= 3:
		return 3
	default:
		return 2
	}
}

// #468-486 and #461. Every source row is an adjacent, atomic confirmation.
// The final row also proves that Primal Champion changes Constitution's
// existing Hit Point contribution exactly once.
func TestIntegrationBarbarianAdvancementRows(t *testing.T) {
	for level := 1; level <= 19; level++ {
		for _, choice := range []struct {
			name  string
			faces []int
			gain  int
		}{{"fixed", nil, 9}, {"roll", []int{4}, 6}} {
			t.Run(fmt.Sprintf("%d-to-%d/%s", level, level+1, choice.name), func(t *testing.T) {
				gain := choice.gain
				if level == 19 {
					// New level's d12 result includes the new Constitution
					// modifier. The prior 19 levels each gain two more HP.
					gain += 40
				}
				f := barbarianAdvanceTable(t, level, classLevelXP[level])
				intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice.name}
				f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[level+1]-1)
				if f.previewIntent(intent).Available {
					t.Fatal("offered advancement one XP early")
				}
				f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[level+1])
				before := campaignSnapshot(t, f.campaign)
				preview := f.previewIntent(intent)
				terminal, err := f.featureEngine().PreviewAdvancement(context.Background(), f.campaign, choice.name)
				f.must(err)
				wantRow := fmt.Sprintf("Barbarian level %d requires %d total XP", level+1, classLevelXP[level+1])
				if !preview.Available || preview.ExpectedRevision != terminal.ExpectedRevision || strings.Join(preview.Options, "\n") != strings.Join(terminal.Options, "\n") || !strings.Contains(preview.Options[0], wantRow) || campaignSnapshot(t, f.campaign) != before {
					t.Fatalf("web/TUI preview differs: web=%+v tui=%+v", preview, terminal)
				}
				request := f.request(preview, uuid.Nil)
				f.rollsBack(request, choice.faces, actionStages...)
				request, result := f.races(request, choice.faces...)
				f.replays(request, result)
				receipt := receiptAs[srd521.AdvancementReceipt](t, result)
				sheet := f.sheet()
				if receipt.Class != "barbarian" || receipt.LevelAfter != level+1 || receipt.HPGain != gain || f.hp() != 1 || sheet.Proficiency.Value != srd521.ProficiencyBonus(level+1) || sheet.MaxHP.Value != 14+(level-1)*9+gain || f.number(`SELECT level FROM player_characters WHERE id=$1`, f.actor) != level+1 {
					t.Fatalf("row %d receipt=%+v sheet=%+v", level+1, receipt, sheet)
				}
				if got := f.resources(sheet)[srd521.FeatureRage]; got != fmt.Sprintf("%d/%d", barbarianRageMaximum(level+1)-1, barbarianRageMaximum(level+1)) {
					t.Fatalf("row %d rage=%s", level+1, got)
				}
				if level == 19 {
					if sheet.Abilities["strength"].Score != 20 || sheet.Abilities["constitution"].Score != 18 || !srd521.HasFeature(sheet, "primal-champion") {
						t.Fatalf("Primal Champion was not projected once: %+v", sheet)
					}
				}
				if f.previewIntent(intent).Available {
					t.Fatal("advanced twice")
				}
			})
		}
	}
}

// The next row must refuse a missing required Barbarian choice before it can
// roll, mutate the sheet, or create a receipt.
func TestIntegrationBarbarianAdvancementRejectsIncompleteChoices(t *testing.T) {
	f := barbarianAdvanceTable(t, 3, classLevelXP[4])
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,barbarian_choices,masteries}','["Greataxe","Handaxe"]'::jsonb) WHERE id=$1`, f.actor)
	intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "roll"}
	before := campaignSnapshot(t, f.campaign)
	if preview := f.previewIntent(intent); preview.Available || preview.Reason == "" || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("accepted a missing third mastery: %+v", preview)
	}
	if f.faces.calls != 0 {
		t.Fatalf("preview rolled %d dice", f.faces.calls)
	}
}

// #497. A later-class Barbarian uses the same confirmation transaction and
// keeps first-class state intact. The shared multiclass validator owns the
// Strength prerequisite and the non-stacking projection.
func TestIntegrationFighterBarbarianEntry(t *testing.T) {
	for _, choice := range []struct {
		name  string
		faces []int
		gain  int
	}{{"fixed", nil, 9}, {"roll", []int{4}, 6}} {
		t.Run(choice.name, func(t *testing.T) {
			f := newResourceTable(t, "fighter", 1, 13)
			stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
				"class": "fighter", "fighting_style": "", "skills": []string{"athletics", "insight"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": 4,
				"abilities":  map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 12, "charisma": 12},
				"multiclass": map[string]any{"profile": srd521.MulticlassProfile, "isolated_entitlement": true, "classes": []map[string]any{{"class": "fighter", "level": 4}}, "enter": map[string]any{"class": "barbarian", "masteries": []string{"Greataxe", "Handaxe"}}},
			}, "custom": map[string]int{"keep": 7}})
			f.must(err)
			f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=1,max_hp=36,level=4,experience=$3 WHERE id=$1`, f.actor, string(stats), classLevelXP[5])
			intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice.name}
			f.exec(`UPDATE player_characters SET stats=stats #- '{srd521,multiclass,enter,masteries}' WHERE id=$1`, f.actor)
			before := campaignSnapshot(t, f.campaign)
			if p := f.previewIntent(intent); p.Available || !strings.Contains(p.Reason, "melee weapon") || campaignSnapshot(t, f.campaign) != before {
				t.Fatal("omitted mastery selections should prevent entry")
			}
			f.exec(`UPDATE player_characters SET stats=$2::jsonb WHERE id=$1`, f.actor, string(stats))
			before = campaignSnapshot(t, f.campaign)
			preview := f.previewIntent(intent)
			if !preview.Available || !strings.Contains(strings.Join(preview.Options, " "), "Enter Barbarian") || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview=%+v", preview)
			}
			request := f.request(preview, uuid.Nil)
			f.rollsBack(request, choice.faces, actionStages...)
			request, result := f.races(request, choice.faces...)
			f.replays(request, result)
			receipt := receiptAs[srd521.AdvancementReceipt](t, result)
			sheet := f.sheet()
			granted := func(id string) bool {
				return slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == id })
			}
			if receipt.Entered != "barbarian" || receipt.HPGain != choice.gain || receipt.LevelAfter != 5 || f.hp() != 1 || sheet.Proficiency.Value != 3 || !srd521.IsMulticlassFixture(sheet) || !granted(srd521.FeatureRage) || !granted(srd521.FeatureUnarmoredDefense) || !granted("weapon-mastery") || f.previewIntent(intent).Available {
				t.Fatalf("receipt=%+v sheet=%+v", receipt, sheet)
			}
		})
	}
}

// Revalidating the prepared action protects against an eligibility change and
// does not consume the HP die.
func TestIntegrationBarbarianAdvancementRevalidatesBeforeRolling(t *testing.T) {
	f := barbarianAdvanceTable(t, 8, classLevelXP[9])
	preview := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "roll"})
	request := f.request(preview, uuid.Nil)
	f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[9]-1)
	before := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, request); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("stale confirmation: %v rolls=%d", err, f.faces.calls)
	}
}
