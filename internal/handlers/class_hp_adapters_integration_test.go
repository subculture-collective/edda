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

// Each HP owner exercises exact live-CON gains on both later entry and an
// adjacent class-level raise. A fresh fixture is used per transition.
func TestIntegrationClassHPAdapters(t *testing.T) {
	for _, adapter := range []struct {
		class      string
		die, fixed int
	}{
		{"ranger", 10, 6}, {"sorcerer", 6, 4}, {"wizard", 6, 4}, {"warlock", 8, 5},
	} {
		for _, tc := range []struct {
			class, choice, skill     string
			level, hp, xp, die, face int
			faces                    []int
			classes                  []srd521.ClassLevel
		}{
			{adapter.class, "fixed", map[string]string{"ranger": "perception"}[adapter.class], 4, 36, 6500, adapter.die, adapter.fixed, nil, []srd521.ClassLevel{{Class: "fighter", Level: 4}}},
			{adapter.class, "roll", "", 5, 36 + adapter.fixed + 2, 14000, adapter.die, adapter.die, []int{adapter.die}, []srd521.ClassLevel{{Class: "fighter", Level: 4}, {Class: adapter.class, Level: 1}}},
		} {
			t.Run(fmt.Sprintf("%s/%s", tc.class, tc.choice), func(t *testing.T) {
				f := newResourceTable(t, "fighter", 1, 13)
				b := srd521.Build{Class: "fighter", Skills: []string{"athletics", "insight"}, Armor: "none", HitDice: tc.level, Abilities: map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 13, "wisdom": 13, "charisma": 13}, Multiclass: &srd521.MulticlassFixture{Profile: srd521.MulticlassProfile, Entitled: true, Classes: tc.classes, Enter: srd521.MulticlassEntry{Class: tc.class, Skill: tc.skill}}}
				if tc.class == "ranger" && tc.skill != "" {
					b.Multiclass.Enter.Masteries, b.Multiclass.Enter.RangerSpells = []string{"Longsword", "Longbow"}, []string{"cure-wounds", "goodberry"}
				}
				if tc.class == "sorcerer" {
					b.Multiclass.Enter = sorcererMulticlassChoices(tc.level - 3)
				}
				if tc.class == "wizard" {
					if tc.level-3 >= 2 {
						b.Skills = append(b.Skills, "arcana")
					}
					b.Multiclass.Enter = wizardMulticlassChoices(tc.level - 3)
				}
				stats, err := json.Marshal(map[string]any{"srd521": b})
				f.must(err)
				f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=1,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, string(stats), tc.hp, tc.level, tc.xp-1)
				intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: tc.choice}
				if f.previewIntent(intent).Available {
					t.Fatal("advanced below the post-transition total XP threshold")
				}
				f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, tc.xp)
				if tc.class == "sorcerer" {
					for _, c := range f.sheet().Capabilities {
						if c.ID == srd521.FeatureMetamagic || c.ID == "prepared-spell-sorcerer-shield" {
							t.Fatal("pending selections granted before confirmation")
						}
					}
				}
				before := campaignSnapshot(t, f.campaign)
				p := f.previewIntent(intent)
				terminal, err := f.featureEngine().PreviewAdvancement(context.Background(), f.campaign, tc.choice)
				if err != nil || terminal == nil || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision || !jsonEqual(t, terminal.Options, p.Options) {
					t.Fatalf("terminal does not agree with the preview for %s: %+v %v", tc.class, terminal, err)
				}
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
				f.rollsBack(req, tc.faces, actionStages...)
				winner, result := f.races(req, tc.faces...)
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
				if tc.class == "sorcerer" {
					if !strings.Contains(p.Options[0], fmt.Sprintf("%d total XP required", tc.xp)) || (r.ClassLevel == 1 && !strings.Contains(p.Options[0], "Later-class proficiencies: none")) {
						t.Fatal("missing Sorcerer XP or proficiency information")
					}
					if !strings.Contains(r.SorcererChoices, "Fire Bolt") || !strings.Contains(p.Options[0], r.SorcererChoices) || !strings.Contains(result.Narrative, r.SorcererChoices) || (r.ClassLevel == 2 && !strings.Contains(r.SorcererChoices, "subtle-spell")) {
						t.Fatal("missing confirmed Sorcerer selections")
					}
				}
				if r.Class != tc.class || r.ClassLevel != tc.level-3 || r.LevelAfter != tc.level+1 || r.Die != tc.face || r.HPGain != tc.face+2 || r.Choice != tc.choice || after.Proficiency.Value != 3 || after.MaxHP.Value != tc.hp+tc.face+2 || f.hp() != 1 || !strings.Contains(result.Narrative, fmt.Sprintf("d%d value %d", tc.die, tc.face)) {
					t.Fatalf("receipt %+v, narrative %s", r, result.Narrative)
				}
				if f.previewIntent(intent).Available {
					t.Fatal("offered duplicate transition")
				}
				f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,constitution}','16'),max_hp=max_hp+level WHERE id=$1`, f.actor)
				for range 2 {
					sheet := f.sheet()
					if sheet.MaxHP.Value != tc.hp+tc.face+2+tc.level+1 || sheet.HP.Value != 1 {
						t.Fatal("retroactive Constitution must use each attained level once without healing")
					}
				}
				f.replays(winner, result)
			})
		}
	}
}

func wizardMulticlassChoices(level int) srd521.MulticlassEntry {
	var cantrips, firstLevel []string
	for _, spell := range srd521.WizardSpellList() {
		switch spell.Level {
		case 0:
			cantrips = append(cantrips, spell.ID)
		case 1:
			firstLevel = append(firstLevel, spell.ID)
		}
	}
	bookSize := 6 + 2*(level-1)
	book := append([]string(nil), firstLevel[:bookSize]...)
	entry := srd521.MulticlassEntry{Class: "wizard", WizardSpellbook: &srd521.WizardSpellbook{
		Cantrips: append([]string(nil), cantrips[:srd521.WizardCantripCount(level)]...),
		Book:     book,
		Prepared: append([]string(nil), book[:srd521.WizardPreparedCount(level)]...),
	}}
	if level >= 2 {
		entry.WizardScholar = "arcana"
	}
	return entry
}
