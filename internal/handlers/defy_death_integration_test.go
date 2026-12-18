//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationDefyDeathOwnedSave(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		level, maxHP, xp             int
		faces                        []int
		die, hp, successes, failures int
	}{
		{"natural eighteen", 18, 148, 305000, []int{1, 17}, 18, 1, 0, 0},
		{"natural nineteen", 18, 148, 305000, []int{18, 2}, 19, 1, 0, 0},
		{"seventeen is an ordinary success", 18, 148, 305000, []int{2, 16}, 17, 0, 2, 0},
		{"double one retains two failures", 18, 148, 305000, []int{0, 0}, 1, 0, 1, 2},
		{"Fighter seventeen cannot revive on eighteen", 17, 140, 265000, []int{17}, 18, 0, 2, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := rallyTable(t, tc.level, 0, tc.maxHP, tc.xp, 14)
			c.exec(`UPDATE player_characters SET stats=stats||'{"srd521_conditions":{"unconscious":true,"prone":true},"srd521_death_saves":{"successes":1},"srd521_heroic_inspiration":true}'::jsonb WHERE id=$1`, c.actor)
			before := campaignSnapshot(t, c.campaign)
			terminal, err := c.engine().PreviewDeathSave(t.Context(), c.campaign)
			c.must(err)
			intent := game.ActionIntent{Kind: srd521.DeathSave}
			req := c.request(intent, uuid.Nil)
			if !terminal.Available || terminal.ExpectedRevision != req.ExpectedRevision || strings.Contains(strings.Join(terminal.Options, " "), "Defy Death") != (tc.level >= 18) || campaignSnapshot(t, c.campaign) != before {
				t.Fatalf("TUI/web preview: %+v", terminal)
			}
			foreign := req
			foreign.ActionID, foreign.Intent.ActorID = uuid.New(), uuid.New()
			c.refused(foreign, engine.ErrActionRefresh)
			var result *engine.TurnResult
			if tc.hp == 1 {
				c.rollsBack(req, tc.faces, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
				c.dice.calls, c.dice.values = 0, slices.Clone(tc.faces)
				var wg sync.WaitGroup
				var results [2]*engine.TurnResult
				var errs [2]error
				for i := range results {
					wg.Go(func() { results[i], errs[i] = c.engine().ConfirmAction(t.Context(), c.campaign, req) })
				}
				wg.Wait()
				for i, err := range errs {
					if err == nil {
						result = results[i]
					} else if !errors.Is(err, engine.ErrTurnInProgress) {
						t.Fatal(err)
					}
				}
				if result == nil || c.dice.calls != len(tc.faces) {
					t.Fatalf("save race: %v (%d dice)", errs, c.dice.calls)
				}
			} else {
				result = c.confirm(req, tc.faces...)
			}
			saved := campaignSnapshot(t, c.campaign)
			if replay := c.confirm(req); replay.Narrative != result.Narrative || campaignSnapshot(t, c.campaign) != saved {
				t.Fatal("replay changed save")
			}
			r := receiptAs[srd521.ZeroHPReceipt](t, result)
			if r.Die != tc.die || r.HPAfter != tc.hp || r.After.Successes != tc.successes || r.After.Failures != tc.failures || (tc.level >= 18 && (r.DeathSaveMode != "advantage" || len(r.DeathSaveDice) != 2 || !slices.Contains(r.SourceIDs, srd521.DefyDeathSource))) {
				t.Fatalf("save: %+v", r)
			}
			var stats []byte
			c.must(testPool.QueryRow(t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, c.actor).Scan(&stats))
			conditions, err := srd521.DecodeConditions(stats)
			c.must(err)
			held, err := srd521.DecodeHeroicInspiration(stats)
			c.must(err)
			window, err := srd521.DecodeHeroicWindow(stats)
			c.must(err)
			if !conditions.IsProne() || conditions.IsUnconscious() != (tc.hp == 0) || c.sheet().HP.Value != tc.hp || !held || window != nil {
				t.Fatalf("condition/HP or unregistered reroll: %+v held=%t window=%+v", conditions, held, window)
			}
		})
	}
}

func TestIntegrationDefyDeathOwnTurnDoesNotTriggerRally(t *testing.T) {
	c := rallyTable(t, 18, 55, 148, 305000, 14)
	npc := c.foe(15, "none")
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, npc), 4, 18, 1)
	enc, err := game.ReadEncounter(t.Context(), testPool, c.campaign)
	c.must(err)
	enc.Active().HP = 0
	enc.Active().Conditions = srd521.Conditions{Unconscious: true, Prone: true}
	c.exec(`UPDATE player_characters SET hp=0 WHERE id=$1`, c.actor)
	calls, err := json.Marshal([]map[string]any{{"Result": map[string]any{"encounter": enc}}})
	c.must(err)
	c.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,MAX(turn_number)+1,'Trusted state','meta','',$2 FROM session_logs WHERE campaign_id=$1`, c.campaign, calls)
	p, err := c.engine().PreviewChampionEndTurn(t.Context(), c.campaign)
	c.must(err)
	req := c.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil)
	if !p.Available || p.ExpectedRevision != req.ExpectedRevision {
		t.Fatalf("trusted terminal End Turn: %+v", p)
	}
	result := c.confirm(req, 1, 17)
	var payload struct {
		DeathSave *srd521.ZeroHPReceipt `json:"death_save"`
	}
	c.must(json.Unmarshal(result.AppliedToolCalls[0].Result, &payload))
	if rallied(t, result) != nil || payload.DeathSave == nil || payload.DeathSave.Die != 18 || payload.DeathSave.HPAfter != 1 || c.sheet().HP.Value != 1 {
		t.Fatalf("turn: %s %+v", result.Narrative, payload.DeathSave)
	}
	c.confirm(req)
	if c.sheet().HP.Value != 1 {
		t.Fatal("replay changed revived HP")
	}
}
