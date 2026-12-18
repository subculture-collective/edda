//go:build integration

package handlers_test

import (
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

func fighterProgressionTable(t *testing.T, level int) *featureTable {
	t.Helper()
	f := newResourceTable(t, "fighter", level, 10)
	kinds := 3
	for _, threshold := range []int{4, 10, 16} {
		if level >= threshold {
			kinds++
		}
	}
	choices := &srd521.FighterChoices{Masteries: fighterWeapons[:kinds], Style: "defense", Replacement: "archery", Champion: level == 2}
	if level >= 6 {
		choices.AdditionalStyle = "two-weapon-fighting"
	}
	if level == 3 || level == 9 || level == 15 {
		choices.NextMastery = fighterWeapons[kinds]
	}
	features := srd521.FeatureFixture{Profile: srd521.FeatureFixtureProfile, Entitled: true, SecondWindSpent: 1, FighterChoices: choices}
	if level >= 2 {
		features.ActionSurgeSpent = 1
	}
	if level >= 3 {
		features.Subclass = "champion"
	}
	if level >= 9 {
		features.IndomitableSpent = 1
	}
	data, err := json.Marshal(features)
	f.must(err)
	f.exec(`UPDATE player_characters SET hp=1,experience=$2,stats=jsonb_set(jsonb_set(stats,'{srd521,features}',$3::jsonb),'{srd521,armor}','"chain-mail"') WHERE id=$1`, f.actor, classLevelXP[level+1], data)
	return f
}

func TestIntegrationFighterProgressionRows(t *testing.T) {
	for level := 1; level < 20; level++ {
		for _, tc := range []struct {
			choice string
			faces  []int
			gain   int
		}{{"fixed", nil, 8}, {"roll", []int{3}, 5}} {
			t.Run(fmt.Sprintf("%d-%s", level, tc.choice), func(t *testing.T) {
				f := fighterProgressionTable(t, level)
				before := campaignSnapshot(t, f.campaign)
				p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: tc.choice})
				terminal, err := f.featureEngine().PreviewAdvancement(t.Context(), f.campaign, tc.choice)
				f.must(err)
				if !p.Available || !terminal.Available || !slices.Equal(p.Options, terminal.Options) || p.ExpectedRevision != terminal.ExpectedRevision || !strings.Contains(p.Options[0], "Replace Defense with Archery") || campaignSnapshot(t, f.campaign) != before || f.faces.calls != 0 {
					t.Fatalf("wrong or mutating preview %+v / %+v", p, terminal)
				}
				if f.sheet().Defenses["armor-class"].Value != 17 {
					t.Fatal("replacement applied before confirmation")
				}
				req := f.request(p, uuid.Nil)
				f.rollsBack(req, tc.faces, actionStages...)
				req, result := f.races(req, tc.faces...)
				f.replays(req, result)
				r := receiptAs[srd521.AdvancementReceipt](t, result)
				s := f.sheet()
				if r.Class != "fighter" || r.ClassLevel != level+1 || r.HPGain != tc.gain || f.hp() != 1 || s.MaxHP.Value != 12+(level-1)*8+tc.gain || s.Defenses["armor-class"].Value != 16 || !srd521.HasFeat(s, "archery") || srd521.HasFeat(s, "two-weapon-fighting") != (level >= 6) || srd521.HasRemarkableAthlete(s) != (level >= 2) || !slices.Equal(r.SourceIDs, p.SourceIDs) {
					t.Fatalf("bad saved advancement %+v", r)
				}
				for _, resource := range s.Resources {
					switch resource.ID {
					case srd521.FeatureSecondWind, srd521.ActionSurge, srd521.FeatureIndomitable:
						spent := 1
						if resource.ID == srd521.ActionSurge && level == 1 || resource.ID == srd521.FeatureIndomitable && level == 8 {
							spent = 0
						}
						if resource.Maximum-resource.Current != spent {
							t.Fatalf("spent uses changed %+v", resource)
						}
					}
				}
				if f.previewIntent(req.Intent).Available {
					t.Fatal("advanced twice")
				}
			})
		}
	}
}

func TestIntegrationFighterProgressionStaleStyle(t *testing.T) {
	f := fighterProgressionTable(t, 6)
	preview := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "roll"})
	req := f.request(preview, uuid.Nil)
	f.exec(`UPDATE player_characters SET stats=stats #- '{srd521,features,fighter_choices,replacement}' WHERE id=$1`, f.actor)
	before := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("stale style decision rolled or changed state: %v", err)
	}
}

func TestIntegrationFighterProgressionMasterySwap(t *testing.T) {
	f := fighterProgressionTable(t, 3)
	rest := game.ActionIntent{Kind: srd521.LongRest, EntryID: "+weapon-mastery=Dagger>Warhammer"}
	p := f.previewIntent(rest)
	if !p.Available {
		t.Fatalf("rest unavailable %s", p.Reason)
	}
	f.roll(f.request(p, uuid.Nil))
	if f.number(`SELECT (stats#>>'{srd521,features,fighter_choices,masteries,0}'='Warhammer')::int FROM player_characters WHERE id=$1`, f.actor) != 1 {
		t.Fatal("rest lost replacement")
	}
	if f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}).Available {
		t.Fatal("staged duplicate mastery was credited on level-up")
	}
}

func TestIntegrationFighterStyleDecisions(t *testing.T) {
	for _, tc := range []struct{ entry, base, extra, label string }{
		{"fixed+keep+archery", "defense", "archery", "Archery"},
		{"roll+great-weapon-fighting+two-weapon-fighting", "great-weapon-fighting", "two-weapon-fighting", "Two-Weapon Fighting"},
	} {
		t.Run(tc.entry, func(t *testing.T) {
			f := fighterProgressionTable(t, 6)
			f.exec(`UPDATE player_characters SET stats=stats #- '{srd521,features,fighter_choices,additional_style}' #- '{srd521,features,fighter_choices,replacement}' WHERE id=$1`, f.actor)
			before := campaignSnapshot(t, f.campaign)
			for _, bad := range []string{"roll", "roll+keep", "roll+keep+defense", "roll+archery+archery", "roll+defense+archery", "fixed+alert+archery", "roll+archery+alert", "roll++archery", "fixed+archery+two-weapon-fighting+extra"} {
				if f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: bad}).Available {
					t.Fatalf("accepted %s", bad)
				}
			}
			p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: tc.entry})
			tui, err := f.featureEngine().PreviewAdvancement(t.Context(), f.campaign, tc.entry)
			f.must(err)
			if !p.Available || !tui.Available || !slices.Equal(tui.Options, p.Options) || !strings.Contains(p.Options[0], tc.label) || campaignSnapshot(t, f.campaign) != before || f.faces.calls != 0 {
				t.Fatal("changed before confirmation or invalid preview", p)
			}
			req := f.request(p, uuid.Nil)
			faces := []int{}
			if strings.HasPrefix(tc.entry, "roll+") {
				faces = []int{5}
			}
			req, result := f.races(req, faces...)
			f.replays(req, result)
			r := receiptAs[srd521.AdvancementReceipt](t, result)
			sheet := f.sheet()
			if !strings.Contains(r.FighterChoices, tc.label) || !srd521.HasFeat(sheet, tc.base) || !srd521.HasFeat(sheet, tc.extra) || srd521.HasFeat(sheet, "defense") != (tc.base == "defense") {
				t.Fatalf("wrong styles after reload: %+v", r)
			}
		})
	}
}

func TestIntegrationFighterConfirmedRowChoices(t *testing.T) {
	for _, tc := range []struct {
		from   int
		choice string
	}{{2, "champion"}, {3, "Warhammer"}, {9, "Greataxe"}, {15, "Rapier"}} {
		t.Run(tc.choice, func(t *testing.T) {
			f := fighterProgressionTable(t, tc.from)
			f.exec(`UPDATE player_characters SET stats=stats #- '{srd521,features,fighter_choices,champion}' #- '{srd521,features,fighter_choices,next_mastery}' WHERE id=$1`, f.actor)
			if tc.from != 2 && (!slices.Contains(f.sheet().FighterMasteryOptions, tc.choice) || slices.Contains(f.sheet().FighterMasteryOptions, "Dagger")) {
				t.Fatal("wrong mastery options")
			}
			for _, entry := range []string{"fixed+keep", "roll+keep+Dagger", "fixed+keep+invalid"} {
				if f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: entry}).Available {
					t.Fatal("accepted invalid row choice", entry)
				}
			}
			p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed+keep+" + strings.ToLower(tc.choice)})
			if !p.Available || !strings.Contains(strings.ToLower(p.Options[0]), strings.ToLower(tc.choice)) {
				t.Fatal("missing decision", p)
			}
			req, result := f.races(f.request(p, uuid.Nil))
			f.replays(req, result)
			sheet := f.sheet()
			if !srd521.HasRemarkableAthlete(sheet) || !srd521.HasFeat(sheet, "defense") || srd521.HasFeat(sheet, "archery") {
				t.Fatal("saved subclass or style invalid")
			}
			if tc.from != 2 && !slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool {
				return c.ID == srd521.FeatureWeaponMastery && strings.Contains(c.Label, tc.choice)
			}) {
				t.Fatal("missing mastery after confirmation")
			}
		})
	}
}
