package tui

import (
	"context"
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type packRulingMock struct {
	rulingMock
	cast uuid.UUID
	got  []game.PackRuling
}

func (m *packRulingMock) RulingScene(ctx context.Context, c, owner, actor uuid.UUID) (*game.RulingScene, error) {
	s, err := m.rulingMock.RulingScene(ctx, c, owner, actor)
	if err != nil {
		return nil, err
	}
	s.SpectralPackRevision, s.SpectralPackCast = "pose", &m.cast
	s.SpectralPackCreatures = []game.RulingExit{{ID: m.to, Name: "Known rival"}}
	return s, nil
}

func (m *packRulingMock) DeclareSpectralPack(_ context.Context, _, owner uuid.UUID, d game.PackRuling) error {
	if owner == m.owner {
		m.got = append(m.got, d)
	}
	return nil
}

func TestTUISpectralPackMoveRuling(t *testing.T) {
	m := &packRulingMock{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, cast: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = db.ToPgUUID(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	for _, refused := range []string{
		"/gm pack-move 31 10 visible-clear-unoccupied 1",
		"/gm pack-move 30 10 occupied 1",
		"/gm pack-move 30 10 visible-clear-unoccupied 2",
	} {
		u.send(refused)
		u.send("/confirm-gm")
	}
	u.send("/gm pack-move 30 10 visible-clear-unoccupied 1")
	u.send("/cancel-gm")
	if len(m.got) != 0 {
		t.Fatal("a refused or cancelled ruling was written", m.got)
	}
	u.send("/gm pack-move 30 10 visible-clear-unoccupied 1")
	u.send("/confirm-gm")
	if len(m.got) != 1 {
		t.Fatal(m.got)
	}
	d := m.got[0]
	if !d.Valid() || d.Actor != m.actor || d.Scene != m.from || d.Revision != "pose" || *d.Cast != m.cast || *d.Travel != 30 || *d.Distance != 10 || !reflect.DeepEqual(d.Creatures, []uuid.UUID{m.to}) {
		t.Fatalf("%+v", d)
	}
}
