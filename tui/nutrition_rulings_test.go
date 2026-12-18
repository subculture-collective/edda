package tui

import (
	"context"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type foodRulingMock struct {
	rulingMock
	ration uuid.UUID
	saved  bool
	writes int
}

func (m *foodRulingMock) RulingScene(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.RulingScene, error) {
	s, err := m.rulingMock.RulingScene(ctx, campaign, owner, actor)
	if err != nil {
		return nil, err
	}
	s.Nutrition = &game.NutritionPlan{Revision: "food-current", Day: 1, SecondsRemaining: 57600, Rations: []game.NutritionRation{{ID: m.ration, Name: "Owned ration", Quantity: 10}}}
	if m.saved {
		s.Nutrition.Day = 2
		s.Nutrition.LastReason = "Half a ration, no save."
	}
	return s, nil
}
func (m *foodRulingMock) DeclareNutritionDay(_ context.Context, _, owner uuid.UUID, d game.NutritionDeclaration) (*game.NutritionReceipt, error) {
	if owner != m.owner || d.Actor != m.actor || d.Location != m.from || d.Revision != "food-current" || d.Validate() != nil || *d.Quarters != 2 || d.Item == nil || *d.Item != m.ration {
		return nil, engine.ErrRulingNotFound
	}
	m.saved = true
	m.writes++
	return &game.NutritionReceipt{Reason: "Half a ration, no save."}, nil
}
func TestTUIDailyFoodOwner(t *testing.T) {
	m := &foodRulingMock{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, ration: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.shows("Ration 1: Owned ration")
	for _, bad := range []string{"/gm food 2 1", "/gm food 5 1", "/gm food 0 1", "/gm food 2 2 discard"} {
		u.send(bad)
		u.send("/confirm-gm")
	}
	u.send("/gm food 2 1 discard")
	u.shows("Settle all actual food on day 1")
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if m.writes != 0 {
		t.Fatal("cancel or malformed command wrote")
	}
	u.send("/gm food 2 1 discard")
	u.send("/confirm-gm")
	u.send("/confirm-gm")
	if m.writes != 1 {
		t.Fatal("duplicate food confirmation")
	}
	u.shows("Half a ration, no save.")
	u.send("/gm")
	u.shows("Last private food receipt")
}

type waterRulingMock struct {
	foodRulingMock
	skin uuid.UUID
}

func (m *waterRulingMock) RulingScene(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.RulingScene, error) {
	s, err := m.foodRulingMock.RulingScene(ctx, campaign, owner, actor)
	if err != nil {
		return nil, err
	}
	s.Nutrition.Tracked = true
	s.Nutrition.WaterTracked = m.saved
	s.Nutrition.Waterskins = []game.NutritionRation{{ID: m.skin, Name: "Owned waterskin", Quantity: 1}}
	return s, nil
}
func (m *waterRulingMock) DeclareNutritionDay(_ context.Context, _, owner uuid.UUID, d game.NutritionDeclaration) (*game.NutritionReceipt, error) {
	if owner != m.owner || d.Actor != m.actor || d.Location != m.from || d.Validate() != nil || d.Quarters == nil || *d.Quarters != 2 || d.Item == nil || *d.Item != m.ration || d.Water == nil || *d.Water.Pints != 8 || *d.Water.Waterskin != m.skin {
		return nil, engine.ErrRulingNotFound
	}
	m.saved = true
	m.writes++
	return &game.NutritionReceipt{Reason: "Drank 8 pints; full source unlock."}, nil
}
func TestTUIDailyWaterOwner(t *testing.T) {
	m := &waterRulingMock{foodRulingMock: foodRulingMock{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, ration: uuid.New()}, skin: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.shows("Waterskin 1: Owned waterskin")
	for _, bad := range []string{"/gm water skip 8 1 spring 8 4,4 empty", "/gm water 2:1:discard 8 1 spring 8 8 empty", "/gm water 2:1:discard 8 1 spring 7 4,4 empty"} {
		u.send(bad)
		u.send("/confirm-gm")
	}
	cmd := "/gm water 2:1:discard 8 1 spring 8 4,4 empty"
	u.send(cmd)
	u.shows("8 of 8 required water pints")
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if m.writes != 0 {
		t.Fatal("invalid or cancel wrote")
	}
	u.send(cmd)
	u.send("/confirm-gm")
	u.send("/confirm-gm")
	if m.writes != 1 {
		t.Fatal("duplicate wrote")
	}
	u.shows("Drank 8 pints")
	u.send("/gm")
	u.shows("Daily water also must be settled")
	u.send("/gm food 2 1 discard")
	u.send("/confirm-gm")
	if m.writes != 1 {
		t.Fatal("water omitted")
	}
}
