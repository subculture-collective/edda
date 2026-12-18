//go:build integration

package handlers_test

import (
	"context"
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

// Cleric rows are built directly from independent prior saved choices. The
// request contains only the next level's HP choice and selections.
func clericProgressionTable(t *testing.T, level int, hp string) (*featureTable, string) {
	t.Helper()
	features := map[string]any{"divine_order": srd521.DivineOrderProtector, "slots_spent": []int{1}, "other_metadata": "kept"}
	if level >= 2 {
		features["channel_divinity_spent"] = 1
	}
	if level >= 3 {
		features["subclass"] = srd521.LifeDomain
	}
	if level >= 7 {
		features["blessed_strikes"] = srd521.BlessedStrikesDivine
	}
	if level >= srd521.DivineInterventionLevel {
		features["divine_intervention_spent"] = 1
	}
	var spells []string
	for _, spell := range srd521.ClericSpellList() {
		if _, ok := srd521.CohortSpellByID(spell.ID); !ok || slices.Contains(srd521.LifeDomainSpells(level), spell.ID) || (spell.Level > 0 && srd521.FullCasterSlots(level)[spell.Level-1] == 0) {
			continue
		}
		if spell.Level == 0 && len(spells) < srd521.ClericCantrips(level) {
			spells = append(spells, spell.ID)
			continue
		}
		if spell.Level > 0 {
			prepared := 0
			for _, id := range spells {
				if listed, ok := srd521.ClericListSpell(id); ok && listed.Level > 0 {
					prepared++
				}
			}
			if prepared < srd521.ClericPreparedCount(level) {
				spells = append(spells, spell.ID)
			}
		}
	}
	f := newClericTable(t, level, features, spells...)
	f.exec(`UPDATE player_characters SET hp=1,experience=$2 WHERE id=$1`, f.actor, classLevelXP[level+1])
	for _, group := range f.sheet().ClericLevelChoices {
		if len(group.Replace) != 0 {
			continue
		}
		for i := 0; i < group.Count; i++ {
			hp += "+" + group.Verb + "/" + group.Options[i]
		}
	}
	return f, hp
}

func TestIntegrationClericProgressionRows(t *testing.T) {
	for level := 1; level < 19; level++ {
		for _, tc := range []struct {
			choice string
			faces  []int
			gain   int
		}{{"fixed", nil, 7}, {"roll", []int{3}, 5}} {
			t.Run(fmt.Sprintf("%d-%s", level, tc.choice), func(t *testing.T) {
				f, entry := clericProgressionTable(t, level, tc.choice)
				before := campaignSnapshot(t, f.campaign)
				p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry})
				terminal, err := f.featureEngine().PreviewAdvancement(t.Context(), f.campaign, entry)
				f.must(err)
				if !p.Available || !terminal.Available || !slices.Equal(p.Options, terminal.Options) || p.ExpectedRevision != terminal.ExpectedRevision || !strings.Contains(p.Options[0], "Cleric level") || campaignSnapshot(t, f.campaign) != before || f.faces.calls != 0 {
					t.Fatalf("preview: %s / %s", p.Reason, terminal.Reason)
				}
				req := f.request(p, uuid.Nil)
				f.rollsBack(req, tc.faces, actionStages...)
				req, result := f.races(req, tc.faces...)
				f.replays(req, result)
				r := receiptAs[srd521.AdvancementReceipt](t, result)
				sheet := f.sheet()
				if r.Class != "cleric" || r.ClassLevel != level+1 || r.HPGain != tc.gain || f.hp() != 1 || sheet.MaxHP.Value != 10+(level-1)*7+tc.gain || !slices.Equal(r.SourceIDs, p.SourceIDs) || r.ClericChoices == "" || !strings.Contains(p.Options[0], r.ClericChoices) || srd521.ClericLevel(sheet) != level+1 {
					t.Fatalf("bad saved Cleric row: %+v", r)
				}
				saved := f.savedBuild()
				cantrips, spells := 0, 0
				for _, id := range saved.Casting.SpellCohort.Spells {
					listed, ok := srd521.ClericListSpell(id)
					if !ok {
						t.Fatalf("saved unlisted Cleric spell %q", id)
					}
					if listed.Level == 0 {
						cantrips++
					} else {
						spells++
					}
				}
				if saved.Features.DivineOrder != srd521.DivineOrderProtector || (level+1 >= 3 && saved.Features.Subclass != srd521.LifeDomain) || (level+1 >= 7 && saved.Features.BlessedStrikes == "") {
					t.Fatalf("saved feature choices: %+v", saved.Features)
				}
				if cantrips != srd521.ClericCantrips(level+1) || spells != srd521.ClericPreparedCount(level+1) {
					t.Fatalf("saved Cleric spells: cantrips=%d prepared=%d got %v", cantrips, spells, saved.Casting.SpellCohort.Spells)
				}
				if saved.Features.SlotsSpent == nil || (level >= 2 && saved.Features.ChannelDivinitySpent != 1) || (level >= srd521.DivineInterventionLevel && saved.Features.DivineInterventionSpent != 1) {
					t.Fatalf("spent resources changed: %+v", saved.Features)
				}
				if f.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats#>>'{srd521,features,other_metadata}'='kept'`, f.actor) != 1 {
					t.Fatal("unrelated metadata changed")
				}
				if f.previewIntent(req.Intent).Available {
					t.Fatal("advanced twice")
				}
			})
		}
	}
}

func TestIntegrationClericProgressionStale(t *testing.T) {
	f, entry := clericProgressionTable(t, 1, "roll")
	p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry})
	req := f.request(p, uuid.Nil)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,spells,0}','"resistance"') WHERE id=$1`, f.actor)
	before := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("stale Cleric choice: %v", err)
	}
}

func TestIntegrationClericProgressionCantripReplacement(t *testing.T) {
	f, entry := clericProgressionTable(t, 5, "fixed")
	groups := f.sheet().ClericLevelChoices
	i := slices.IndexFunc(groups, func(g srd521.CasterLevelChoice) bool { return g.Verb == "swap-cantrip" })
	if i < 0 {
		t.Fatal("missing optional cantrip replacement")
	}
	group := groups[i]
	if len(group.Replace) == 0 || len(group.Options) == 0 {
		t.Fatal("missing optional cantrip replacement")
	}
	entry += "+swap-cantrip/" + group.Replace[0] + "/" + group.Options[0]
	p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry})
	if !p.Available {
		t.Fatal(p.Reason)
	}
	req := f.request(p, uuid.Nil)
	result := f.roll(req)
	f.replays(req, result)
	saved := f.savedBuild()
	if saved.Features.ClericCantripReplacedAt != 6 || !slices.Contains(saved.Casting.SpellCohort.Spells, group.Options[0]) || slices.Contains(saved.Casting.SpellCohort.Spells, group.Replace[0]) {
		t.Fatalf("replacement did not persist: %+v", saved.Features)
	}
}
