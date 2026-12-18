//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func acrobaticRuling(t *testing.T, f *featureTable, mode string) game.MovementRuling {
	t.Helper()
	scene, err := f.featureEngine().RulingScene(t.Context(), f.campaign, testUserID, f.actor)
	if err != nil || scene.Location == nil || scene.MovementRevision == "" {
		t.Fatalf("scene=%+v err=%v", scene, err)
	}
	return game.MovementRuling{Actor: f.actor, Location: *scene.Location, Revision: scene.MovementRevision, Mode: mode, Check: "not-required"}
}

func TestIntegrationAcrobaticMovement(t *testing.T) {
	for _, tc := range []struct {
		mode      string
		difficult bool
		cost      int
	}{{"acrobatic-wall", false, 20}, {"acrobatic-wall", true, 30}, {"acrobatic-liquid", false, 10}, {"acrobatic-liquid", true, 20}} {
		t.Run(fmt.Sprintf("%s/difficult=%t", tc.mode, tc.difficult), func(t *testing.T) {
			f := newMonkTable(t, 9, 64000)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			if tc.difficult {
				f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
					e.Hail = &combat.SpellHail{CasterID: f.target, Members: []uuid.UUID{f.actor}, Round: e.Round, Turn: e.Turn}
					return nil
				})
			}
			rule := acrobaticRuling(t, f, tc.mode)
			f.must(f.featureEngine().DeclareMovementStep(t.Context(), f.campaign, testUserID, rule))
			before := campaignSnapshot(t, f.campaign)
			preview := f.previewIntent(game.ActionIntent{Kind: combat.EncounterMove})
			want := tc.cost
			if !preview.Available || !slices.Contains(preview.SourceIDs, "srd-5.2.1:character/feature/monk/acrobatic-movement") || len(preview.Costs) != 1 || preview.Costs[0].Amount != want || !strings.Contains(strings.Join(preview.Options, " "), "10 feet") || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview=%+v want cost %d", preview, want)
			}
			request := f.request(preview, uuid.Nil)
			f.rollsBack(request, nil, [2]string{"session_logs", "INSERT"})
			request, result := f.races(request)
			f.replays(request, result)
			if !strings.Contains(result.Narrative, fmt.Sprintf("Moved 10 feet by %s for %d feet", tc.mode, want)) {
				t.Fatalf("wrong movement receipt: %q", result.Narrative)
			}
			f.refused(game.ActionIntent{Kind: combat.EncounterMove}, "Movement ruling changed")
			if got := f.encounter().Budget; got.Movement != 45-want || got.Moved != 10 {
				t.Fatalf("budget=%+v", got)
			}
		})
	}
}

func TestIntegrationAcrobaticMovementRevalidates(t *testing.T) {
	move := game.ActionIntent{Kind: combat.EncounterMove}
	for _, tc := range []struct {
		name   string
		change func(*featureTable)
	}{
		{"shield", func(f *featureTable) {
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','true') WHERE id=$1`, f.actor)
		}},
		{"armor", func(f *featureTable) {
			f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,armor}','"chain-mail"'),'{srd521,abilities,strength}','13') WHERE id=$1`, f.actor)
		}},
		{"off turn", func(f *featureTable) {
			f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
				e.Advance()
				return nil
			})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newMonkTable(t, 9, 48000)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			rule := acrobaticRuling(t, f, "acrobatic-wall")
			eng := f.featureEngine()
			f.must(eng.DeclareMovementStep(t.Context(), f.campaign, testUserID, rule))
			req := f.request(f.previewIntent(move), uuid.Nil)
			tc.change(f)
			before := campaignSnapshot(t, f.campaign)
			if p := f.previewIntent(move); p.Available || p.Reason == "" {
				t.Fatalf("changed state: %+v", p)
			}
			if _, err := eng.ConfirmAction(t.Context(), f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("stale movement changed state: %v", err)
			}
		})
	}
}

func TestIntegrationAcrobaticMovementRequiresGrantAndRuling(t *testing.T) {
	move := game.ActionIntent{Kind: combat.EncounterMove}
	young := newMonkTable(t, 8, 34000)
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	rule := acrobaticRuling(t, young, "acrobatic-liquid")
	young.must(young.featureEngine().DeclareMovementStep(t.Context(), young.campaign, testUserID, rule))
	young.refused(move, "unarmored Monk of level 9")

	f := newMonkTable(t, 9, 48000)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	raw, err := json.Marshal(acrobaticRuling(t, f, "acrobatic-liquid"))
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_movement_step}',$2::jsonb) WHERE id=$1`, f.actor, string(raw))
	f.refused(move, "confirmed GM ruling")
}
