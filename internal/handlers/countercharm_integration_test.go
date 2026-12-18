//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func countercharmTable(t *testing.T, self bool) *featureTable {
	t.Helper()
	f := newBardTable(t, 7, 16)
	f.facts(`"distance_feet":30,"line_of_sight":true,"cover":"none"`)
	f.act(combat.EncounterStart, "", f.target, 18, 2)
	target := f.target
	if self {
		target = f.actor
	} else {
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			for i := range e.Actors {
				if e.Actors[i].ID == target {
					e.Actors[i].Ally = true
				}
			}
			return nil
		})
	}
	pending := srd521.PendingCountercharm{ID: "private-failure", EncounterID: f.encounter().ID.String(), TargetID: target.String(), Condition: srd521.ConditionFrightened, Ability: "wisdom", Modifier: 1, DC: 14, Die: 2, Source: "srd-5.2.1:content/spells/fear", Creator: f.target.String()}
	raw, err := json.Marshal(pending)
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_countercharm}',$2::jsonb) WHERE id=$1`, f.actor, raw)
	return f
}

func TestIntegrationCountercharm(t *testing.T) {
	for _, self := range []bool{false, true} {
		t.Run(map[bool]string{false: "ally at 30 feet succeeds", true: "self fails"}[self], func(t *testing.T) {
			f := countercharmTable(t, self)
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(game.ActionIntent{Kind: srd521.CountercharmAction})
			terminal, err := f.featureEngine().PreviewCountercharm(t.Context(), f.campaign)
			f.must(err)
			if !p.Available || p.ExpectedRevision != terminal.ExpectedRevision || len(p.Costs) != 1 || p.Costs[0].ResourceID != "reaction" || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview: %v", p.Reason)
			}
			req := f.request(p, uuid.Nil)
			faces := []int{2, 18}
			if self {
				faces[1] = 4
			}
			f.rollsBack(req, faces, actionStages...)
			req, result := f.races(req, faces...)
			f.replays(req, result)
			receipt := receiptAs[srd521.CountercharmReceipt](t, result)
			if receipt.Success == self || receipt.ConditionApplied != self || !slices.Equal(receipt.Dice, faces) || receipt.Die != faces[1] || receipt.Total != faces[1]+1 || !slices.Equal(receipt.SourceIDs, p.SourceIDs) {
				t.Fatalf("receipt: %+v", receipt)
			}
			safe, _ := json.Marshal([]any{p, receipt})
			for _, hidden := range []string{"private-failure", "spells/fear", `"dc":`, `"modifier":1`} {
				if strings.Contains(string(safe), hidden) {
					t.Fatal("disclosed hidden trigger", hidden)
				}
			}
			saved := f.encounter()
			if saved.Reaction.Available || !saved.Budget.Action || !saved.Budget.BonusAction || f.savedBuild().Features.InspirationSpent != 0 || f.previewIntent(p.Intent).Available || f.number(`SELECT (stats ? 'srd521_countercharm')::int FROM player_characters WHERE id=$1`, f.actor) != 0 {
				t.Fatal("incorrect cost or trigger consumption")
			}
			if saved.Active().Conditions.Has(srd521.ConditionFrightened) != self {
				t.Fatal("incorrect effect after reroll")
			}
		})
	}
}

func TestIntegrationCountercharmStaleAndOutOfRange(t *testing.T) {
	f := countercharmTable(t, false)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.CountercharmAction})
	req := f.request(p, uuid.Nil)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { feet := 31; e.Space.DistanceFeet = &feet; return nil })
	before := campaignSnapshot(t, f.campaign)
	f.faces.calls = 0
	if f.previewIntent(p.Intent).Available {
		t.Fatal("offered at 31 feet")
	}
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, req); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 || campaignSnapshot(t, f.campaign) != before {
		t.Fatal("stale reaction", err)
	}
}
