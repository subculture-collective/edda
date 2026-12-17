//go:build integration

package handlers_test

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"testing"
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
