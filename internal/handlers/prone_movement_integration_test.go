//go:build integration

package handlers_test

import (
	"context"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

func TestIntegrationProneMovement(t *testing.T) {
	c := newClassTable(t, "feat_selection.json", 1, 12, 0, nil)
	foe := c.foe(60, "none")
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, foe), 14, 0)
	for _, step := range []struct {
		kind  string
		left  int
		prone bool
	}{{combat.EncounterDropProne, 30, true}, {combat.EncounterMove, 20, true}, {combat.EncounterStand, 5, false}} {
		before := campaignSnapshot(t, c.campaign)
		req := c.request(game.ActionIntent{Kind: step.kind}, uuid.Nil)
		if before != campaignSnapshot(t, c.campaign) {
			t.Fatal("preview mutated")
		}
		c.rollsBack(req, nil, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
		first := c.confirm(req)
		if c.confirm(req).TurnNumber != first.TurnNumber {
			t.Fatal("retry")
		}
		e, err := game.ReadEncounter(context.Background(), testPool, c.campaign)
		c.must(err)
		if e.Budget.Movement != step.left || e.Active().IsProne() != step.prone || !e.Budget.Action || !e.Budget.BonusAction || c.sheet().Prone != step.prone {
			t.Fatal(step, e.Budget.Movement, e.Active().Conditions)
		}
		req.Intent.EntryID = "burning"
		c.refused(req, engine.ErrActionIDConflict)
	}
}

func TestIntegrationProneCompeting(t *testing.T) {
	c := newClassTable(t, "feat_selection.json", 1, 12, 0, nil)
	ctx := engine.WithActor(context.Background(), c.actor)
	foe := c.foe(60, "none")
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, foe), 14, 0)
	p, err := c.engine().PreviewDropProne(ctx, c.campaign)
	c.must(err)
	if p == nil || !p.Available || len(p.Costs) != 0 {
		t.Fatal("TUI drop unavailable")
	}
	if c.prepare(game.ActionIntent{Kind: combat.EncounterDropProne, Quantity: 30}).Available {
		t.Fatal("forged allowance")
	}
	c.refused(c.request(game.ActionIntent{Kind: combat.EncounterDropProne}, foe), engine.ErrActionRefresh)
	if c.prepare(game.ActionIntent{Kind: combat.EncounterDropProne, EntryID: "burning"}).Available {
		t.Fatal("burning")
	}
	if crawl, err := c.engine().PreviewCrawl(ctx, c.campaign); err != nil || crawl.Available {
		t.Fatal("standing crawl")
	}
	errs := make(chan error, 2)
	for range 2 {
		e := c.engine()
		req := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
		go func() { _, err := e.ConfirmAction(ctx, c.campaign, req); errs <- err }()
	}
	if (<-errs == nil) == (<-errs == nil) {
		t.Fatal("expected one winner")
	}
	if !c.sheet().Prone {
		t.Fatal("private reload")
	}
	crawl, err := c.engine().PreviewCrawl(ctx, c.campaign)
	c.must(err)
	if !crawl.Available || len(crawl.Costs) != 1 || crawl.Costs[0].Amount != 10 {
		t.Fatal("crawl", crawl.Reason)
	}
	c.confirm(c.request(crawl.Intent, uuid.Nil))
	stand, err := c.engine().PreviewStand(ctx, c.campaign)
	c.must(err)
	if !stand.Available || len(stand.Costs) != 1 || stand.Costs[0].Amount != 15 {
		t.Fatal("stand", stand.Reason)
	}
	c.confirm(c.request(stand.Intent, uuid.Nil))
	if c.sheet().Prone {
		t.Fatal("stale Prone")
	}
}
