package tui

import (
	"context"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type betweenTUIFixture struct {
	rulingMock
	bear, bones uuid.UUID
	saved       []game.CreatureBetween
}

func (f *betweenTUIFixture) RulingScene(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.RulingScene, error) {
	s, err := f.rulingMock.RulingScene(ctx, campaign, owner, actor)
	if err == nil {
		s.BetweenRevision = "current-positions"
		s.BetweenCreatures = []game.BetweenChoice{{ID: f.bear, Name: "Bruin", Foe: true, Sizes: []string{"medium", "large"}}, {ID: f.bones, Name: "Bones", Foe: true, Sizes: []string{"medium"}}}
	}
	return s, err
}

func (f *betweenTUIFixture) DeclareCreatureBetween(_ context.Context, _, _ uuid.UUID, d game.CreatureBetween) error {
	f.saved = append(f.saved, d)
	return nil
}

func TestTUIOwnerRulesTheCreatureBetween(t *testing.T) {
	f := &betweenTUIFixture{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, bear: uuid.New(), bones: uuid.New()}
	u := newExplorationTUI(t, &f.explorationMock)
	u.a.engine = f
	u.a.campaign.CreatedBy = db.ToPgUUID(f.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(f.owner)
	u.send("/gm")
	u.shows("Creature 1: Bruin (foe, medium or large)")

	// The size must be named when the scene allows two, and must be one of them.
	for _, bad := range []string{"/gm between 3 2", "/gm between 1 2", "/gm between 1 2 small", "/gm between 1 1 large", "/gm between nobody"} {
		u.send(bad)
		u.send("/confirm-gm")
	}
	u.send("/gm between 1 2 large")
	if len(f.saved) != 0 {
		t.Fatalf("saved without confirmation: %+v", f.saved)
	}
	u.send("/confirm-gm")
	u.send("/gm")
	u.send("/gm between none")
	u.send("/confirm-gm")
	if len(f.saved) != 2 {
		t.Fatalf("rulings: %+v", f.saved)
	}
	first, second := f.saved[0], f.saved[1]
	if first.Creature == nil || *first.Creature != f.bear || first.Size != "large" || !slices.Equal(first.Foes, []uuid.UUID{f.bones}) || first.Actor != f.actor || first.Location != f.from || first.Revision != "current-positions" {
		t.Fatalf("ruling: %+v", first)
	}
	if second.Creature != nil || len(second.Foes) != 0 {
		t.Fatalf("withdrawal: %+v", second)
	}
}
