//go:build integration

package handlers_test

import (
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

func heroicWarriorIntent(choice string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.HeroicWarrior, EntryID: choice}
}

func heroicWarriorHeld(t *testing.T, c *classTable) bool {
	t.Helper()
	var held bool
	c.must(testPool.QueryRow(t.Context(), `SELECT COALESCE((stats->>'srd521_heroic_inspiration')::boolean,false) FROM player_characters WHERE id=$1`, c.actor).Scan(&held))
	return held
}

func TestIntegrationHeroicWarriorGainAndExistingPool(t *testing.T) {
	c := rallyTable(t, 10, 84, 84, 64000, 14)
	if p := c.prepare(heroicWarriorIntent(srd521.HeroicWarriorGain)); p.Available {
		t.Fatal("downtime offered Heroic Warrior")
	}
	npc := c.foe(15, "none")
	start := c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, npc), 4, 18, 1)
	if !strings.Contains(start.Narrative, "Heroic Warrior is available") || heroicWarriorHeld(t, c) {
		t.Fatal("did not offer inert choice at own start")
	}
	before := campaignSnapshot(t, c.campaign)
	p, err := c.engine().PreviewHeroicWarrior(t.Context(), c.campaign, srd521.HeroicWarriorGain)
	c.must(err)
	req := c.request(heroicWarriorIntent(srd521.HeroicWarriorGain), uuid.Nil)
	if !p.Available || p.ExpectedRevision != req.ExpectedRevision || len(p.Costs) != 0 || campaignSnapshot(t, c.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, different := range []struct{ actor, target uuid.UUID }{{uuid.New(), uuid.Nil}, {c.actor, uuid.New()}} {
		forged := req
		forged.ActionID, forged.Intent.ActorID, forged.TargetID = uuid.New(), different.actor, different.target
		c.refused(forged, engine.ErrActionRefresh)
	}
	c.rollsBack(req, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	var wg sync.WaitGroup
	var results [2]*engine.TurnResult
	var errs [2]error
	for i := range results {
		wg.Go(func() { results[i], errs[i] = c.engine().ConfirmAction(t.Context(), c.campaign, req) })
	}
	wg.Wait()
	var result *engine.TurnResult
	for i, err := range errs {
		if err == nil {
			result = results[i]
		} else if !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	if result == nil || !heroicWarriorHeld(t, c) {
		t.Fatal("no single successful grant")
	}
	r := receiptAs[srd521.HeroicWarriorReceipt](t, result)
	if r.HeldBefore || !r.HeldAfter || r.Window.HistoryTurn != start.TurnNumber || r.Window.Turn.OwnerID != c.actor.String() {
		t.Fatalf("receipt: %+v", r)
	}
	stale := req
	stale.ActionID = uuid.New()
	c.refused(stale, engine.ErrActionRefresh)
	endPreview, err := c.engine().PreviewChampionEndTurn(t.Context(), c.campaign)
	c.must(err)
	endRequest := c.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil)
	if !endPreview.Available || endPreview.ExpectedRevision != endRequest.ExpectedRevision {
		t.Fatalf("Heroic Warrior terminal End Turn: %+v", endPreview)
	}
	ended := c.confirm(endRequest)
	if strings.Contains(ended.Narrative, "Heroic Warrior is available") || c.prepare(heroicWarriorIntent(srd521.HeroicWarriorGain)).Available {
		t.Fatal("a held flag opened a second window")
	}
	if replay := c.confirm(req); replay.TurnNumber != result.TurnNumber || replay.Narrative != result.Narrative {
		t.Fatal("exact replay lost after history advanced")
	}
	// The gain remains the ordinary typed-die pool. Spend it through the
	// existing registered weapon miss window, with no new adapter.
	weapon := c.item("Dagger", "weapon", `{"srd521_id":"dagger"}`, true)
	// The construct is at 15 ft. A thrown Dagger is an existing legal attack.
	c.confirm(c.request(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: weapon.String() + "+throw"}, npc), 0)
	rr := c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterRollChoice, EntryID: srd521.RollHeroic}, uuid.Nil), 0)
	attack := receiptAs[srd521.AttackReceipt](t, rr)
	if heroicWarriorHeld(t, c) || attack.RollChoice == nil || !attack.RollChoice.Spent {
		t.Fatal("the existing weapon pool did not consume the gain")
	}

	if c.prepare(heroicWarriorIntent(srd521.HeroicWarriorGain)).Available {
		t.Fatal("spending the pool reopened this turn")
	}
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil))
	if !c.prepare(heroicWarriorIntent(srd521.HeroicWarriorGain)).Available {
		t.Fatal("next own turn did not offer a new window")
	}
}

func TestIntegrationHeroicWarriorDeclineAndExpiry(t *testing.T) {
	for _, cause := range []string{"decline", "action", "other actor history", "held", "level9"} {
		t.Run(cause, func(t *testing.T) {
			level, hp, xp := 10, 84, 64000
			if cause == "level9" {
				level, hp, xp = 9, 76, 48000
			}
			c := rallyTable(t, level, hp, hp, xp, 14)
			if cause == "held" {
				c.exec(`UPDATE player_characters SET stats=stats||'{"srd521_heroic_inspiration":true}'::jsonb WHERE id=$1`, c.actor)
			}
			npc := c.foe(15, "none")
			c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, npc), 4, 18, 1)
			if slices.Contains([]string{"held", "level9"}, cause) {
				if p := c.prepare(heroicWarriorIntent(srd521.HeroicWarriorGain)); p.Available {
					t.Fatalf("invalid window: %+v", p)
				}
				return
			}
			gain := c.request(heroicWarriorIntent(srd521.HeroicWarriorGain), uuid.Nil)
			switch cause {
			case "decline":
				d := c.request(heroicWarriorIntent(srd521.HeroicWarriorDecline), uuid.Nil)
				r := receiptAs[srd521.HeroicWarriorReceipt](t, c.confirm(d))
				if r.HeldAfter || r.Choice != srd521.HeroicWarriorDecline {
					t.Fatalf("decline: %+v", r)
				}
			case "action":
				c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterDodge}, uuid.Nil))
			case "other actor history":
				c.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response) SELECT $1,COALESCE(MAX(turn_number),0)+1,'Other actor acts','game_action','Another action.' FROM session_logs WHERE campaign_id=$1`, c.campaign)
			}
			c.refused(gain, engine.ErrActionRefresh)
			if c.prepare(heroicWarriorIntent(srd521.HeroicWarriorGain)).Available || heroicWarriorHeld(t, c) {
				t.Fatal("expired window could grant")
			}
		})
	}
}
