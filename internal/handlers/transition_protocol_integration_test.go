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

// #968 exercises the existing #429 transaction, including the case where
// class level 2 and total level 6 have different XP and proficiency rows.
func TestIntegrationAdvancementProtocol(t *testing.T) {
	for _, tc := range []struct {
		level, hp, xp int
		skill         string
		classes       []srd521.ClassLevel
	}{
		{4, 36, 6500, "perception", []srd521.ClassLevel{{Class: "fighter", Level: 4}}},
		{5, 44, 14000, "", []srd521.ClassLevel{{Class: "fighter", Level: 4}, {Class: "ranger", Level: 1}}},
	} {
		t.Run(fmt.Sprintf("total-%d", tc.level+1), func(t *testing.T) {
			f := newResourceTable(t, "fighter", 1, 13)
			b := srd521.Build{Class: "fighter", Skills: []string{"athletics", "insight"}, Armor: "none", HitDice: tc.level, Abilities: map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 13, "charisma": 12}, Multiclass: &srd521.MulticlassFixture{Profile: srd521.MulticlassProfile, Entitled: true, Classes: tc.classes, Enter: srd521.MulticlassEntry{Class: "ranger", Skill: tc.skill}}}
			entry := tc.skill != ""
			if entry {
				b.Multiclass.Enter.Masteries, b.Multiclass.Enter.RangerSpells = []string{"Longsword", "Longbow"}, []string{"cure-wounds", "goodberry"}
			}
			stats, err := json.Marshal(map[string]any{"srd521": b})
			f.must(err)
			f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=1,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, string(stats), tc.hp, tc.level, tc.xp-1)
			intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "roll"}
			if f.previewIntent(intent).Available {
				t.Fatal("advanced below the post-transition total XP threshold")
			}
			f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, tc.xp)
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent)
			req := f.request(p, uuid.Nil)
			if before != campaignSnapshot(t, f.campaign) || f.faces.calls != 0 {
				t.Fatal("preview mutated the campaign or rolled")
			}
			if _, err := f.featureEngine().ConfirmAction(context.Background(), uuid.New(), req); err == nil {
				t.Fatal("foreign confirmation")
			}
			stale := req
			stale.ExpectedRevision += "x"
			if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("stale confirmation: %v", err)
			}
			f.rollsBack(req, []int{7}, actionStages...)
			winner, result := f.races(req, 7)
			f.replays(winner, result)
			saved, err := f.featureEngine().GetActionReceipt(context.Background(), f.campaign, winner.ActionID)
			f.must(err)
			if saved == nil || saved.Result == nil || saved.Status != "completed" || !jsonEqual(t, saved.Result.AppliedToolCalls, result.AppliedToolCalls) {
				t.Fatal("reconnect lost the committed roll")
			}
			if other, err := f.featureEngine().GetActionReceipt(context.Background(), uuid.New(), winner.ActionID); err != nil || other != nil {
				t.Fatal("foreign receipt")
			}
			if f.number(`SELECT (stats#>>'{srd521,hit_dice}')::int FROM player_characters WHERE id=$1`, f.actor) != tc.level+1 {
				t.Fatal("expected exactly one additional hit die")
			}
			r := receiptAs[srd521.AdvancementReceipt](t, result)
			after := f.sheet()
			if r.Class != "ranger" || r.ClassLevel != tc.level-3 || r.LevelAfter != tc.level+1 || r.Die != 7 || r.HPGain != 9 || r.Choice != "roll" || after.Proficiency.Value != 3 || after.MaxHP.Value != tc.hp+9 || f.hp() != 1 || !strings.Contains(result.Narrative, "d10 value 7") {
				t.Fatalf("receipt %+v, narrative %s", r, result.Narrative)
			}
			const summary = "Weapon Mastery (Longsword, Longbow)"
			if entry != (r.ClassChoices != "") || entry != strings.Contains(result.Narrative, summary) || entry != strings.Contains(strings.Join(p.Options, " "), summary) {
				t.Fatalf("level 1 choices: %q %q", r.ClassChoices, result.Narrative)
			}
			// Favored Enemy follows the Ranger level, on the entry and on a raise.
			if !slices.ContainsFunc(after.Resources, func(r srd521.Resource) bool { return r.ID == srd521.FeatureFavoredEnemy && r.Maximum == 2 }) {
				t.Fatalf("Favored Enemy: %+v", after.Resources)
			}
			if f.previewIntent(intent).Available {
				t.Fatal("offered duplicate transition")
			}
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,constitution}','16'),max_hp=max_hp+level WHERE id=$1`, f.actor)
			for range 2 {
				sheet := f.sheet()
				if sheet.MaxHP.Value != tc.hp+9+tc.level+1 || sheet.HP.Value != 1 {
					t.Fatal("retroactive Constitution must use each attained level once without healing")
				}
			}
			f.replays(winner, result)
		})
	}
}
