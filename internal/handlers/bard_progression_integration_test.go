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

// Build the prior row from the player's earlier selections independently of
// the preview/confirmation path. Only this level's entry goes over the wire.
func bardProgressionTable(t *testing.T, level int, hp string) (*featureTable, string) {
	t.Helper()
	f := newResourceTable(t, "bard", level, 16)
	data, err := os.ReadFile("../rules/srd521/testdata/bard_progression.json")
	f.must(err)
	var entries []string
	f.must(json.Unmarshal(data, &entries))
	var spells, expertise []string
	features := srd521.FeatureFixture{Profile: srd521.FeatureFixtureProfile, Entitled: true, ArmorClass: 14, InspirationSpent: 1, SlotsSpent: []int{1}}
	for _, row := range entries[:level] {
		for entry := range strings.SplitSeq(row, "+") {
			parts := strings.Split(entry, "/")
			switch parts[0] {
			case "expertise":
				expertise = append(expertise, parts[1:]...)
			case srd521.CollegeOfLore:
				features.Subclass = srd521.CollegeOfLore
				features.LoreSkills = parts[1:]
			case "learn-discovery":
				features.Discoveries = append(features.Discoveries, parts[1])
			case "learn-bard-cantrip", "learn-bard-spell":
				spells = append(spells, parts[1])
			}
		}
	}
	cast := srd521.CastingBuild{Verbal: true, Somatic: true, Focus: true, SpellCohort: &srd521.SpellCohortFixture{Profile: srd521.BardCastProfile, Entitled: true, Spells: spells}}
	data, err = json.Marshal(map[string]any{"features": features, "casting": cast, "skills": []string{"athletics", "arcana", "history"}, "expertise": expertise})
	f.must(err)
	f.exec(`UPDATE player_characters SET hp=1,experience=$2,stats=jsonb_set(stats,'{srd521}',(stats->'srd521')||$3::jsonb) WHERE id=$1`, f.actor, classLevelXP[level+1], data)
	if entries[level] != "" {
		hp += "+" + entries[level]
	}
	return f, hp
}

func TestIntegrationBardProgressionRows(t *testing.T) {
	for level := 1; level < 20; level++ {
		for _, tc := range []struct {
			choice string
			faces  []int
			gain   int
		}{{"fixed", nil, 7}, {"roll", []int{3}, 5}} {
			t.Run(fmt.Sprintf("%d-%s", level, tc.choice), func(t *testing.T) {
				f, entry := bardProgressionTable(t, level, tc.choice)
				before := campaignSnapshot(t, f.campaign)
				p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry})
				terminal, err := f.featureEngine().PreviewAdvancement(t.Context(), f.campaign, entry)
				f.must(err)
				if !p.Available || !terminal.Available || !slices.Equal(p.Options, terminal.Options) || p.ExpectedRevision != terminal.ExpectedRevision || !strings.Contains(p.Options[0], "Bardic Inspiration") || campaignSnapshot(t, f.campaign) != before || f.faces.calls != 0 {
					t.Fatalf("wrong or mutating preview %v / %v", p.Reason, terminal.Reason)
				}
				req := f.request(p, uuid.Nil)
				f.rollsBack(req, tc.faces, actionStages...)
				req, result := f.races(req, tc.faces...)
				f.replays(req, result)
				r := receiptAs[srd521.AdvancementReceipt](t, result)
				s := f.sheet()
				if r.Class != "bard" || r.ClassLevel != level+1 || r.HPGain != tc.gain || f.hp() != 1 || s.MaxHP.Value != 10+(level-1)*7+tc.gain || !slices.Equal(p.SourceIDs, r.SourceIDs) || r.BardChoices == "" || !strings.Contains(p.Options[0], r.BardChoices) || srd521.BardLevel(s) != level+1 {
					t.Fatalf("bad saved Bard advancement %+v", r)
				}
				for _, res := range s.Resources {
					if (res.ID == srd521.FeatureBardicInspiration || res.ID == "spell-slot-1") && res.Maximum-res.Current != 1 {
						t.Fatal("spent resources changed", res)
					}
				}
				if f.previewIntent(req.Intent).Available {
					t.Fatal("advanced twice")
				}
				bardSkillsSaved(t, f.savedBuild(), s, level+1)
			})
		}
	}
}

// bardSkillsSaved checks #515's Expertise, two skills from level 2 and two more from
// level 9 with a doubled bonus, and #518's three Lore proficiencies from level 3.
func bardSkillsSaved(t *testing.T, b srd521.Build, s *srd521.CharacterSheet, level int) {
	t.Helper()
	expertise, lore := 0, 0
	if level >= 2 {
		expertise = 2
	}
	if level >= 3 {
		lore = 3
	}
	if level >= 9 {
		expertise = 4
	}
	if len(b.Expertise) != expertise || len(b.Features.LoreSkills) != lore {
		t.Fatalf("level %d: Expertise %v, Lore skills %v", level, b.Expertise, b.Features.LoreSkills)
	}
	times := func(skill string) int {
		bonus := 0
		for _, term := range s.Skills[skill].Derivation {
			if strings.Contains(strings.ToLower(term.Label), "proficien") || strings.Contains(term.Label, "Expertise") {
				bonus += term.Value
			}
		}
		return bonus / s.Proficiency.Value
	}
	for _, skill := range b.Expertise {
		if got := times(skill); got != 2 {
			t.Errorf("level %d: Expertise in %s adds the Proficiency Bonus %d times: %+v", level, skill, got, s.Skills[skill])
		}
	}
	for _, skill := range b.Features.LoreSkills {
		if got := times(skill); got < 1 || got == 2 != slices.Contains(b.Expertise, skill) {
			t.Errorf("level %d: Lore's %s adds the Proficiency Bonus %d times: %+v", level, skill, got, s.Skills[skill])
		}
	}
}

func TestIntegrationBardProgressionStale(t *testing.T) {
	f, entry := bardProgressionTable(t, 1, "roll")
	p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry})
	req := f.request(p, uuid.Nil)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,spells,2}','"longstrider"') WHERE id=$1`, f.actor)
	before := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("stale spell decision rolled or changed state: %v", err)
	}
}

func TestIntegrationBardProgressionReplacements(t *testing.T) {
	f, entry := bardProgressionTable(t, 6, "fixed")
	// A spell learned in this step is not a valid replacement source.
	invalid := entry + "+swap-bard-spell/shatter/healing-word"
	before := campaignSnapshot(t, f.campaign)
	if f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: invalid}).Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("offered or applied a swap of a spell not held before this level")
	}
	entry += "+swap-bard-cantrip/mending/true-strike+swap-bard-spell/sleep/healing-word+swap-discovery/fire-bolt/fireball"
	preview := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry})
	if !preview.Available {
		t.Fatal(preview.Reason)
	}
	req := f.request(preview, uuid.Nil)
	result := f.roll(req)
	f.replays(req, result)
	b := f.savedBuild()
	features := b.Features
	if features.BardCantripReplacedAt != 7 || features.BardSpellReplacedAt != 7 || features.BardDiscoveryReplacedAt != 7 ||
		!slices.Equal(features.Discoveries, []string{"fireball", "entangle"}) {
		t.Fatal("replacement limits or discoveries did not persist")
	}
	for _, id := range []string{"true-strike", "healing-word", "shatter"} {
		if !slices.Contains(b.Casting.SpellCohort.Spells, id) {
			t.Errorf("missing %s", id)
		}
	}
	for _, id := range []string{"mending", "sleep", "fireball", "fire-bolt"} {
		if slices.Contains(b.Casting.SpellCohort.Spells, id) {
			t.Errorf("unexpected prepared spell %s", id)
		}
	}
}
