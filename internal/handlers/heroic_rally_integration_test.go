//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func rallyTable(t *testing.T, level, hp, maxHP, xp, constitution int) *classTable {
	t.Helper()
	c := newClassTable(t, "creation_choice.json", level, maxHP, xp, func(b map[string]any) {
		b["class"] = "fighter"
		b["creation_choices"].(map[string]any)["subclass"] = "champion"
		b["abilities"].(map[string]any)["constitution"] = constitution
	})
	c.exec("UPDATE player_characters SET hp=$1 WHERE id=$2", hp, c.actor)
	return c
}

func rallied(t *testing.T, result *engine.TurnResult) *srd521.HeroicRallyReceipt {
	t.Helper()
	var payload struct {
		Rally *srd521.HeroicRallyReceipt `json:"heroic_rally"`
	}
	if len(result.AppliedToolCalls) != 1 {
		t.Fatalf("result: %+v", result)
	}
	if err := json.Unmarshal(result.AppliedToolCalls[0].Result, &payload); err != nil {
		t.Fatal(err)
	}
	return payload.Rally
}

func TestIntegrationHeroicRallyFirstTurnBoundaries(t *testing.T) {
	for _, tc := range []struct{ level, hp, maxHP, xp, constitution, after int }{
		{18, 74, 148, 305000, 14, 81}, {18, 75, 148, 305000, 14, 0}, {18, 47, 94, 305000, 8, 51}, {17, 10, 140, 265000, 14, 0},
	} {
		t.Run(fmt.Sprintf("level%d/hp%d", tc.level, tc.hp), func(t *testing.T) {
			c := rallyTable(t, tc.level, tc.hp, tc.maxHP, tc.xp, tc.constitution)
			npc := c.foe(15, "none")
			before := campaignSnapshot(t, c.campaign)
			p, err := c.engine().PreviewChampionInitiative(t.Context(), c.campaign)
			c.must(err)
			if !p.Available || campaignSnapshot(t, c.campaign) != before {
				t.Fatalf("preview: %+v", p)
			}
			r := c.request(game.ActionIntent{Kind: combat.EncounterStart}, npc)
			if r.ExpectedRevision != p.ExpectedRevision {
				t.Fatal("web and terminal preview diverged")
			}
			faces := []int{4, 18, 1}
			var result *engine.TurnResult
			if tc.after != 0 {
				c.rollsBack(r, faces, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"}, [2]string{"turn_attempts", "INSERT"})
				c.dice.calls, c.dice.values = 0, slices.Clone(faces)
				var wg sync.WaitGroup
				var out [2]*engine.TurnResult
				var failures [2]error
				for i := range out {
					wg.Go(func() { out[i], failures[i] = c.engine().ConfirmAction(t.Context(), c.campaign, r) })
				}
				wg.Wait()
				for i, err := range failures {
					if err == nil {
						result = out[i]
					} else if !errors.Is(err, engine.ErrTurnInProgress) {
						t.Fatal(err)
					}
				}
				if c.dice.calls != 3 || result == nil {
					t.Fatalf("race: %d dice, %v", c.dice.calls, failures)
				}
			} else {
				result = c.confirm(r, faces...)
			}
			a := rallied(t, result)
			if tc.after == 0 && a != nil || tc.after != 0 && (a == nil || a.HPBefore != tc.hp || a.HPAfter != tc.after || a.Turn.OwnerID != c.actor.String()) {
				t.Fatalf("receipt: %+v", a)
			}
			wantHP := tc.hp
			if tc.after != 0 {
				wantHP = tc.after
			}
			if c.sheet().HP.Value != wantHP {
				t.Fatalf("saved HP: %d", c.sheet().HP.Value)
			}
			saved := campaignSnapshot(t, c.campaign)
			if replay := c.confirm(r); replay.Narrative != result.Narrative || campaignSnapshot(t, c.campaign) != saved {
				t.Fatal("replay healed twice")
			}
		})
	}
}

func TestIntegrationHeroicRallyNextTurnOnly(t *testing.T) {
	c := rallyTable(t, 18, 31, 148, 305000, 14)
	npc := c.foe(15, "none")
	start := rallied(t, c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, npc), 4, 18, 1))
	if start == nil || start.HPAfter != 38 {
		t.Fatalf("first start: %+v", start)
	}
	dodge := c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterDodge}, uuid.Nil))
	if rallied(t, dodge) != nil || c.sheet().HP.Value != 38 {
		t.Fatal("an ordinary action granted Rally")
	}
	p, err := c.engine().PreviewChampionEndTurn(t.Context(), c.campaign)
	c.must(err)
	r := c.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil)
	if !p.Available || p.ExpectedRevision != r.ExpectedRevision {
		t.Fatalf("terminal End Turn: %+v", p)
	}
	result := c.confirm(r)
	next := rallied(t, result)
	if next == nil || next.HPBefore != 38 || next.HPAfter != 45 || next.Turn.Round != start.Turn.Round+1 || next.Turn.Sequence == start.Turn.Sequence {
		t.Fatalf("next start: %+v", next)
	}
	c.confirm(r)
	if c.sheet().HP.Value != 45 {
		t.Fatal("end-turn replay healed twice")
	}
}

func TestIntegrationHeroicRallyNeverFollowsRevival(t *testing.T) {
	c := rallyTable(t, 18, 55, 148, 305000, 14)
	npc := c.foe(15, "none")
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, npc), 4, 18, 1)
	// Trusted encounter fixture: the active Champion has since dropped to 0.
	// A natural 20 at their next turn brings them back, but not before Rally.
	enc, err := game.ReadEncounter(t.Context(), testPool, c.campaign)
	c.must(err)
	enc.Active().HP = 0
	enc.Active().Conditions = srd521.Conditions{Unconscious: true, Prone: true}
	c.exec(`UPDATE player_characters SET hp=0 WHERE id=$1`, c.actor)
	calls, err := json.Marshal([]map[string]any{{"Result": map[string]any{"encounter": enc}}})
	c.must(err)
	c.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,MAX(turn_number)+1,'Trusted state','meta','',$2 FROM session_logs WHERE campaign_id=$1`, c.campaign, calls)
	result := c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil), 1, 19)
	if rallied(t, result) != nil || c.sheet().HP.Value != 1 {
		t.Fatalf("Rally incorrectly followed revival: %s", result.Narrative)
	}
}

func TestIntegrationHeroicRallyWaitsForAlertWindow(t *testing.T) {
	c := rallyTable(t, 18, 75, 148, 305000, 14)
	npc := c.foe(15, "none")
	if started := rallied(t, c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, npc), 4, 18, 1)); started != nil {
		t.Fatal("not Bloodied")
	}
	// Recreate the trusted pre-turn snapshot handed to the resolver by
	// Alert, a separately qualified feat. No test-only grant is added.
	enc, err := game.ReadEncounter(t.Context(), testPool, c.campaign)
	c.must(err)
	enc.AlertSwap = true
	enc.Active().HP = 74
	c.exec("UPDATE player_characters SET hp=74 WHERE id=$1", c.actor)
	calls, err := json.Marshal([]map[string]any{{"Result": map[string]any{"encounter": enc}}})
	c.must(err)
	c.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,MAX(turn_number)+1,'Trusted pre-turn','meta','',$2 FROM session_logs WHERE campaign_id=$1`, c.campaign, calls)
	if preview := c.prepare(game.ActionIntent{Kind: combat.EncounterEndTurn}); preview.Available || c.sheet().HP.Value != 74 {
		t.Fatal("Alert window was bypassed or healed during preview")
	}
	r := c.request(game.ActionIntent{Kind: combat.EncounterAlertSwap, EntryID: combat.AlertKeep}, uuid.Nil)
	result := c.confirm(r)
	a := rallied(t, result)
	if a == nil || a.HPAfter != 81 || a.Turn.Round != 1 || a.Turn.Sequence != 1 {
		t.Fatalf("Rally after closing Alert: %+v", a)
	}
	c.confirm(r)
	if c.sheet().HP.Value != 81 {
		t.Fatal("repeated recovery after Alert")
	}
}
