//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #825-842: each qualified isolated Monk row advances exactly once. The
// authoritative class row owns Martial Arts, Focus and movement, while the
// total row owns XP and proficiency.
func TestIntegrationMonkAdvancementRows(t *testing.T) {
	for level := 2; level <= 19; level++ {
		for _, choice := range []struct {
			name  string
			faces []int
			gain  int
		}{{"fixed", nil, 7}, {"roll", []int{4}, 6}} {
			t.Run(fmt.Sprintf("%d-to-%d/%s", level, level+1, choice.name), func(t *testing.T) {
				expectedDie := 6
				switch {
				case level+1 >= 17:
					expectedDie = 12
				case level+1 >= 11:
					expectedDie = 10
				case level+1 >= 5:
					expectedDie = 8
				}
				f := newMonkTable(t, level, classLevelXP[level])
				f.exec(`UPDATE player_characters SET hp=1,stats=jsonb_set(stats,'{srd521,monk,focus_spent}','1'::jsonb) WHERE id=$1`, f.actor)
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
				wantRow := fmt.Sprintf("Monk level %d requires %d total XP. Martial Arts d%d, maximum %d Focus Points, Unarmored Movement +%d feet", level+1, classLevelXP[level+1], expectedDie, srd521.FocusPoints(level+1), srd521.UnarmoredMovementFeet(level+1))
				if !preview.Available || preview.ExpectedRevision != terminal.ExpectedRevision || strings.Join(preview.Options, "\n") != strings.Join(terminal.Options, "\n") || !strings.Contains(preview.Options[0], wantRow) || campaignSnapshot(t, f.campaign) != before {
					t.Fatalf("web/TUI preview differs: web=%+v tui=%+v", preview, terminal)
				}
				request := f.request(preview, uuid.Nil)
				f.rollsBack(request, choice.faces, actionStages...)
				request, result := f.races(request, choice.faces...)
				f.replays(request, result)
				r := receiptAs[srd521.AdvancementReceipt](t, result)
				sheet := f.sheet()
				if r.Class != "monk" || r.LevelAfter != level+1 || r.HPGain != choice.gain || sheet.MonkLevel != level+1 || sheet.MaxHP.Value != 10+(level-1)*7+choice.gain || sheet.Proficiency.Value != srd521.ProficiencyBonus(level+1) || sheet.WalkingSpeed() != 30+srd521.UnarmoredMovementFeet(level+1) || srd521.FocusLeft(sheet) != srd521.FocusPoints(level+1)-1 {
					t.Fatalf("row %d receipt=%+v sheet=%+v", level+1, r, sheet)
				}
				if !strings.Contains(result.Narrative, fmt.Sprintf("Monk level %d saved", level+1)) || !strings.Contains(result.Narrative, "d8") {
					t.Fatalf("narrative=%q", result.Narrative)
				}
				count := 0
				for _, cap := range sheet.Capabilities {
					if cap.ID == srd521.FeatureMartialArts {
						count++
					}
				}
				if srd521.MartialArtsDie(sheet.MonkLevel) != expectedDie || count != 1 || f.previewIntent(intent).Available {
					t.Fatalf("duplicate grant or second advancement, martial arts=%d", count)
				}
			})
		}
	}
}

// The same Monk rows must remain class-scoped in a legal Fighter/Monk build.
func TestIntegrationFighterMonkAdvancementRows(t *testing.T) {
	for monk := 2; monk <= 18; monk++ {
		for _, choice := range []struct {
			name  string
			faces []int
			gain  int
		}{{"fixed", nil, 7}, {"roll", []int{4}, 6}} {
			t.Run(fmt.Sprintf("monk-%d-to-%d/%s", monk, monk+1, choice.name), func(t *testing.T) {
				f := newResourceTable(t, "fighter", 1, 13)
				level, hp := monk+1, 12+monk*7
				expectedDie := srd521.MartialArtsDie(monk + 1)
				stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
					"class": "fighter", "fighting_style": "", "skills": []string{"athletics", "insight"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": level,
					"abilities":  map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 13, "charisma": 12},
					"multiclass": map[string]any{"profile": srd521.MulticlassProfile, "isolated_entitlement": true, "classes": []map[string]any{{"class": "fighter", "level": 1}, {"class": "monk", "level": monk}}, "enter": map[string]any{"class": "monk"}},
				}, "custom": map[string]int{"keep": 7}})
				f.must(err)
				f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=1,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, string(stats), hp, level, classLevelXP[level+1])
				intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice.name}
				preview := f.previewIntent(intent)
				terminal, err := f.featureEngine().PreviewAdvancement(context.Background(), f.campaign, choice.name)
				f.must(err)
				wantRow := fmt.Sprintf("Raise Monk from class level %d to %d", monk, monk+1)
				wantValues := fmt.Sprintf("Monk level %d requires %d total XP. Martial Arts d%d, maximum %d Focus Points, Unarmored Movement +%d feet", monk+1, classLevelXP[level+1], expectedDie, srd521.FocusPoints(monk+1), srd521.UnarmoredMovementFeet(monk+1))
				if !preview.Available || preview.ExpectedRevision != terminal.ExpectedRevision || strings.Join(preview.Options, "\n") != strings.Join(terminal.Options, "\n") || !strings.Contains(preview.Options[0], wantRow) || !strings.Contains(preview.Options[0], wantValues) {
					t.Fatalf("preview web=%+v tui=%+v", preview, terminal)
				}
				request := f.request(preview, uuid.Nil)
				f.rollsBack(request, choice.faces, actionStages...)
				request, result := f.races(request, choice.faces...)
				f.replays(request, result)
				r := receiptAs[srd521.AdvancementReceipt](t, result)
				sheet := f.sheet()
				if r.Raised != "monk" || r.LevelAfter != level+1 || r.HPGain != choice.gain || sheet.MonkLevel != monk+1 || sheet.Proficiency.Value != srd521.ProficiencyBonus(level+1) || sheet.WalkingSpeed() != 30+srd521.UnarmoredMovementFeet(monk+1) || srd521.FocusLeft(sheet) != srd521.FocusPoints(monk+1) || f.hp() != 1 {
					t.Fatalf("receipt=%+v sheet=%+v", r, sheet)
				}
				if f.previewIntent(intent).Available {
					t.Fatal("raised Monk twice")
				}
			})
		}
	}
}

// A valid preview cannot authorize a different actor or survive a change in
// eligibility. Neither failed confirmation gets to roll the HP die.
func TestIntegrationMonkAdvancementRevalidatesBeforeRolling(t *testing.T) {
	f := newMonkTable(t, 8, 48000)
	preview := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "roll"})
	if !strings.Contains(strings.Join(preview.Options, " "), "Acrobatic Movement") {
		t.Fatalf("preview omitted the level 9 grant: %+v", preview)
	}
	for _, foreign := range []bool{true, false} {
		req := f.request(preview, uuid.Nil)
		if foreign {
			req.Intent.ActorID = uuid.New()
		} else {
			f.exec(`UPDATE player_characters SET experience=47999 WHERE id=$1`, f.actor)
		}
		before := campaignSnapshot(t, f.campaign)
		_, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, req)
		if !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("foreign %t: %v, rolls %d", foreign, err, f.faces.calls)
		}
	}
}

func TestIntegrationMonkAdvancementThenOpenHand(t *testing.T) {
	f := newMonkTable(t, 2, 900)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,focus_spent}','1') WHERE id=$1`, f.actor)
	choose := game.ActionIntent{Kind: srd521.ChooseSubclass, EntryID: srd521.OpenHand}
	f.refused(choose, "no open creation choice")
	advance := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "roll"}
	receipt := receiptAs[srd521.AdvancementReceipt](t, f.roll(f.request(f.previewIntent(advance), uuid.Nil), 4))
	if receipt.Die != 4 || receipt.ClassLevel != 3 || srd521.HasFeature(f.sheet(), srd521.FeatureOpenHandTechnique) {
		t.Fatal("advancement chose a subclass or lost the HP roll")
	}
	f.refused(game.ActionIntent{Kind: srd521.ChooseSubclass, EntryID: "champion"}, "no open creation choice")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(choose)
	terminal, err := f.featureEngine().PreviewCreationChoice(t.Context(), f.campaign, srd521.OpenHand)
	f.must(err)
	if !p.Available || terminal == nil || !terminal.Available || p.ExpectedRevision != terminal.ExpectedRevision ||
		!strings.Contains(strings.Join(p.Options, " "), "Open Hand Technique") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("subclass preview: %+v / %+v", p, terminal)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	chosen := receiptAs[srd521.CreationChoiceReceipt](t, result)
	after := f.sheet()
	if chosen.Choice != srd521.OpenHand || len(chosen.GrantIDs) != 1 || !srd521.HasFeature(after, srd521.FeatureOpenHandTechnique) ||
		srd521.HasFeature(after, srd521.FeatureWholenessOfBody) || len(after.CreationChoices) != 0 ||
		after.MaxHP.Value != receipt.MaxHPAfter || srd521.FocusLeft(after) != 2 || f.previewIntent(advance).Available {
		t.Fatalf("choice=%+v after=%+v", chosen, after)
	}
	f.refused(choose, "no open creation choice")
}
