//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Rebuild prior selections independently of the action being exercised.
// The wire request contains only the new level's decisions.
func sorcererProgressionTable(t *testing.T, from int, hp string) (*featureTable, string) {
	t.Helper()
	data, err := os.ReadFile("../rules/srd521/testdata/sorcerer_progression.json")
	var rows []string
	if err != nil || json.Unmarshal(data, &rows) != nil || len(rows) != 20 {
		t.Fatal("invalid test rows", err)
	}
	features := map[string]any{"innate_sorcery_spent": 1, "slots_spent": []int{1}, "other_metadata": "kept"}
	var known, spells []string
	for _, row := range rows[:from] {
		for choice := range strings.SplitSeq(row, "+") {
			parts := strings.Split(choice, "/")
			switch parts[0] {
			case "affinity":
				features["elemental_affinity"] = parts[1]
			case "learn-metamagic":
				known = append(known, parts[1:]...)
			case "learn-sorcerer-cantrip", "learn-sorcerer-spell":
				spells = append(spells, parts[1])
			}
		}
	}
	bonus := 0
	if from >= 2 {
		features["metamagic"] = known
		features["sorcery_points_spent"] = 1
	}
	if from >= 3 {
		features["subclass"] = srd521.DraconicSorcery
		features["draconic_hp"] = true
		bonus = from
	}
	f := newSorcererChoiceTable(t, from, features, spells...)
	f.exec(`UPDATE player_characters SET hp=1,max_hp=max_hp+$2,experience=$3 WHERE id=$1`, f.actor, bonus, classLevelXP[from+1])
	if rows[from] != "" {
		hp += "+" + rows[from]
	}
	return f, hp
}

func TestIntegrationSorcererProgressionRows(t *testing.T) {
	for from := 1; from < 20; from++ {
		if from == 2 || from == 17 {
			continue
		}
		for _, tc := range []struct {
			choice string
			faces  []int
			gain   int
		}{{"fixed", nil, 6}, {"roll", []int{2}, 4}} {
			t.Run(fmt.Sprintf("%d-%s", from, tc.choice), func(t *testing.T) {
				f, entry := sorcererProgressionTable(t, from, tc.choice)
				before := campaignSnapshot(t, f.campaign)
				p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry})
				terminal, err := f.featureEngine().PreviewAdvancement(t.Context(), f.campaign, entry)
				f.must(err)
				if !p.Available || !terminal.Available || !slices.Equal(p.Options, terminal.Options) || p.ExpectedRevision != terminal.ExpectedRevision || !strings.Contains(p.Options[0], "Sorcery Points") || campaignSnapshot(t, f.campaign) != before || f.faces.calls != 0 {
					t.Fatalf("preview: %s / %s", p.Reason, terminal.Reason)
				}
				req := f.request(p, uuid.Nil)
				f.rollsBack(req, tc.faces, actionStages...)
				req, result := f.races(req, tc.faces...)
				f.replays(req, result)
				r := receiptAs[srd521.AdvancementReceipt](t, result)
				sheet := f.sheet()
				gain := tc.gain
				if from >= 3 {
					gain++
				}
				if r.Class != "sorcerer" || r.ClassLevel != from+1 || r.HPGain != gain || f.hp() != 1 || sheet.MaxHP.Value != r.MaxHPBefore+gain || !slices.Equal(r.SourceIDs, p.SourceIDs) || r.SorcererChoices == "" || !strings.Contains(p.Options[0], r.SorcererChoices) || srd521.SorcererLevel(sheet) != from+1 {
					t.Fatalf("bad saved row: %+v", r)
				}
				saved := f.savedBuild()
				if saved.Features.InnateSorcerySpent != 1 || !slices.Equal(saved.Features.SlotsSpent, []int{1}) || (from >= 2 && saved.Features.SorceryPointsSpent != 1) || f.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats#>>'{srd521,features,other_metadata}'='kept'`, f.actor) != 1 {
					t.Fatal("lost spent resources or metadata")
				}
				if f.previewIntent(req.Intent).Available {
					t.Fatal("advanced twice")
				}
			})
		}
	}
}

func TestIntegrationSorcererProgressionStale(t *testing.T) {
	f, entry := sorcererProgressionTable(t, 1, "roll")
	p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry})
	req := f.request(p, uuid.Nil)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,spells,4}','"sleep"') WHERE id=$1`, f.actor)
	before := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("stale Sorcerer choice: %v", err)
	}
}

func TestIntegrationSorcererProgressionReplacements(t *testing.T) {
	f, entry := sorcererProgressionTable(t, 5, "fixed")
	entry += "+swap-sorcerer-spell/sleep/mage-armor+swap-sorcerer-cantrip/fire-bolt/prestidigitation+swap-metamagic/careful-spell/distant-spell"
	p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry})
	if !p.Available {
		t.Fatal(p.Reason)
	}
	req := f.request(p, uuid.Nil)
	f.replays(req, f.roll(req))
	b := f.savedBuild()
	if b.Features.ElementalAffinity != "fire" || b.Features.SorcererCantripReplacedAt != 6 || b.Features.SorcererSpellReplacedAt != 6 || !slices.Equal(b.Features.Metamagic, []string{"distant-spell", "extended-spell"}) || !slices.Contains(b.Casting.SpellCohort.Spells, "mage-armor") || !slices.Contains(b.Casting.SpellCohort.Spells, "prestidigitation") {
		t.Fatal("replacement was lost")
	}
}

func TestIntegrationSorcererMulticlassAdvancement(t *testing.T) {
	for _, from := range []int{4, 5} {
		f := newResourceTable(t, "fighter", 1, 13)
		entry := srd521.MulticlassEntry{Class: "sorcerer", SorcererCantrips: []string{"fire-bolt", "chill-touch", "acid-splash", "ray-of-frost"}, SorcererSpells: []string{"burning-hands", "magic-missile"}}
		classes := []srd521.ClassLevel{{Class: "fighter", Level: 4}}
		if from == 5 {
			classes = append(classes, srd521.ClassLevel{Class: "sorcerer", Level: 1})
			entry.SorcererSpells = append(entry.SorcererSpells, "shield", "sleep")
			entry.Metamagic = []string{"subtle-spell", "extended-spell"}
		}
		b := srd521.Build{Class: "fighter", Armor: "none", HitDice: from, Skills: []string{"athletics", "insight"},
			Abilities:  map[string]int{"strength": 16, "dexterity": 14, "constitution": 14, "intelligence": 10, "wisdom": 13, "charisma": 13},
			Multiclass: &srd521.MulticlassFixture{Profile: srd521.MulticlassProfile, Entitled: true, Classes: classes, Enter: entry}}
		hp := 36 + (from-4)*6
		f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=1,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{"srd521": b}), hp, from, classLevelXP[from+1]-1)
		intent := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}
		if f.previewIntent(intent).Available {
			t.Fatal("wrong XP threshold")
		}
		for _, c := range f.sheet().Capabilities {
			if c.ID == srd521.FeatureMetamagic || c.ID == "prepared-spell-sorcerer-shield" {
				t.Fatal("pending selections granted before confirmation")
			}
		}
		f.exec(`UPDATE player_characters SET experience=$2 WHERE id=$1`, f.actor, classLevelXP[from+1])
		p := f.previewIntent(intent)
		terminal, err := f.featureEngine().PreviewAdvancement(t.Context(), f.campaign, "fixed")
		f.must(err)
		if !p.Available || !terminal.Available || !slices.Equal(p.Options, terminal.Options) || !strings.Contains(p.Options[0], "Fire Bolt") {
			t.Fatalf("missing multiclass preview: %+v", p)
		}
		req := f.request(p, uuid.Nil)
		f.rollsBack(req, nil, actionStages...)
		req, result := f.races(req)
		f.replays(req, result)
		r := receiptAs[srd521.AdvancementReceipt](t, result)
		sheet := f.sheet()
		if r.ClassLevel != from-3 || r.SorcererChoices == "" || !strings.Contains(p.Options[0], r.SorcererChoices) || sheet.MaxHP.Value != hp+6 || f.hp() != 1 || sheet.Proficiency.Value != 3 || f.previewIntent(intent).Available {
			t.Fatalf("wrong multiclass receipt: %+v", r)
		}
	}
}
