//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationPublishBackground(t *testing.T) {
	ctx := context.Background()
	c := newClassTable(t, "feat_selection.json", 1, 12, 0, nil)
	other := newClassTable(t, "feat_selection.json", 1, 12, 0, nil)
	v := uuid.New()
	tool := srd521.EquipmentIdentityForSlug("navigators-tools")
	b := srd521.AuthoredBackground{Name: "Deckhand", Abilities: []string{"strength", "dexterity", "wisdom"}, Skills: []string{"athletics", "perception"}, Tool: tool, Feat: "skilled", Items: []srd521.BackgroundItem{{Identity: tool, Quantity: 1}}, Gold: 25}
	e := c.engine()
	for _, actor := range []uuid.UUID{uuid.Nil, uuid.New()} {
		if err := e.PublishBackground(ctx, c.campaign, actor, v, b); !errors.Is(err, engine.ErrRulingNotFound) {
			t.Fatal(err)
		}
	}
	before := campaignSnapshot(t, c.campaign)
	restore := rejectWrite(t, "srd521_backgrounds", "INSERT")
	err := e.PublishBackground(ctx, c.campaign, testUserID, v, b)
	restore()
	if err == nil {
		t.Fatal("ignored failed write")
	}
	errs := make(chan error, 2)
	for range 2 {
		go func() { errs <- e.PublishBackground(ctx, c.campaign, testUserID, v, b) }()
	}
	wins := 0
	for range 2 {
		err := <-errs
		if err == nil {
			wins++
		} else if !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	if wins == 0 {
		t.Fatal("no committed publication")
	}
	c.must(c.engine().PublishBackground(ctx, c.campaign, testUserID, v, b))
	b.Name = "Updated"
	if err = e.PublishBackground(ctx, c.campaign, testUserID, v, b); !errors.Is(err, engine.ErrActionIDConflict) {
		t.Fatal(err)
	}
	var count int
	c.must(testPool.QueryRow(ctx, `SELECT count(*) FROM srd521_backgrounds WHERE campaign_id IN ($1,$2) AND version_id=$3 AND (campaign_id=$2 OR definition->>'name'='Deckhand')`, c.campaign, other.campaign, v).Scan(&count))
	if count != 1 || before != campaignSnapshot(t, c.campaign) {
		t.Fatal("publication changed player or public history, or incorrect version count")
	}
}
