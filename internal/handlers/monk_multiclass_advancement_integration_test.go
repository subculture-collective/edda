//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestIntegrationMonkMulticlassRaise(t *testing.T) {
	for _, tc := range []struct {
		monk   int
		choice string
		faces  []int
		gain   int
	}{
		{1, "fixed", nil, 7},
	} {
		t.Run(fmt.Sprintf("monk-%d", tc.monk), func(t *testing.T) {
			f := newResourceTable(t, "fighter", 1, 13)
			level, hp := 4+tc.monk, 12+3*8+tc.monk*7
			stats, err := json.Marshal(map[string]any{"srd521": map[string]any{
				"class": "fighter", "fighting_style": "", "skills": []string{"athletics", "insight"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": level,
				"abilities":  map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 13, "charisma": 12},
				"multiclass": map[string]any{"profile": srd521.MulticlassProfile, "isolated_entitlement": true, "classes": []map[string]any{{"class": "fighter", "level": 4}, {"class": "monk", "level": tc.monk}}, "enter": map[string]any{"class": "monk"}},
			}, "custom": map[string]int{"keep": 7}})
			f.must(err)
			f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=1,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, string(stats), hp, level, classLevelXP[level+1]-1)
			intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: tc.choice}
			if p := f.previewIntent(intent); p.Available {
				t.Fatal("raised below the total level's XP")
			}
			f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[level+1])
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent)
			if !p.Available || len(p.Options) != 2 || campaignSnapshot(t, f.campaign) != before || !strings.Contains(p.Options[0], fmt.Sprintf("Raise Monk from class level %d to %d", tc.monk, tc.monk+1)) {
				t.Fatalf("preview=%+v", p)
			}
			terminal, err := f.featureEngine().PreviewAdvancement(context.Background(), f.campaign, tc.choice)
			if err != nil || terminal == nil || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision || !strings.Contains(terminal.Options[0], "Raise Monk from class level 1 to 2") {
				t.Fatalf("terminal preview does not use the shared Monk transition: %+v, %v", terminal, err)
			}
			request := f.request(p, uuid.Nil)
			for _, tc := range []struct {
				name  string
				stale bool
			}{{"stale revision", true}, {"foreign actor", false}} {
				bad := request
				bad.ActionID = uuid.New()
				if tc.stale {
					bad.ExpectedRevision = "stale"
				} else {
					bad.Intent.ActorID = uuid.New()
				}
				if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, bad); err == nil || campaignSnapshot(t, f.campaign) != before {
					t.Fatalf("%s was not rejected without writes: %v", tc.name, err)
				}
			}
			f.rollsBack(request, tc.faces, actionStages...)
			request, result := f.races(request, tc.faces...)
			f.replays(request, result)
			receipt := receiptAs[srd521.AdvancementReceipt](t, result)
			label := fmt.Sprintf("Monk level %d (character level %d)", tc.monk+1, level+1)
			if receipt.Raised != "monk" || receipt.HPGain != tc.gain || receipt.LevelAfter != level+1 || !strings.Contains(result.Narrative, label+" saved") || !strings.Contains(result.Narrative, "d8") {
				t.Fatalf("receipt=%+v narrative=%q", receipt, result.Narrative)
			}
			sheet := f.sheet()
			if f.hp() != 1 || sheet.MaxHP.Value != hp+tc.gain || sheet.Proficiency.Value != 3 || f.number(`SELECT level FROM player_characters WHERE id=$1`, f.actor) != level+1 || f.number(`SELECT (stats->'custom'->>'keep')::int FROM player_characters WHERE id=$1`, f.actor) != 7 {
				t.Fatalf("sheet=%+v", sheet)
			}
			if sheet.MonkLevel != 2 || sheet.Speed == nil || sheet.Speed.Value != 40 || sheet.FocusSaveDC == nil || sheet.FocusSaveDC.Value != 12 || srd521.FocusLeft(sheet) != 2 {
				t.Fatalf("Monk row 2 was not projected independently of level 6: %+v", sheet)
			}
			foundDie := false
			for _, cap := range sheet.Capabilities {
				if cap.ID == srd521.FeatureMartialArts && strings.Contains(cap.Label, "d6") {
					foundDie = true
				}
			}
			if !foundDie {
				t.Fatal("Monk row 2 Martial Arts d6 missing")
			}
			if p := f.previewIntent(intent); p.Available {
				t.Fatal("raised twice")
			}
		})
	}
}
