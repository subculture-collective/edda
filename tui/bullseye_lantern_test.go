package tui

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"reflect"
	"testing"
)

type bullseyeMock struct{ rulingMock }

func (m *bullseyeMock) RulingScene(ctx context.Context, c, owner, actor uuid.UUID) (*game.RulingScene, error) {
	s, err := m.rulingMock.RulingScene(ctx, c, owner, actor)
	if err != nil {
		return nil, err
	}
	s.BullseyeRevision = "cone"
	s.BullseyeLanterns = []game.RulingExit{{ID: m.to, Name: "Bullseye Lantern"}}
	s.BullseyeTargets = []game.RulingExit{{ID: m.actor, Name: "Known Rival"}}
	return s, nil
}
func (m *bullseyeMock) DeclareBullseye(_ context.Context, _, owner uuid.UUID, d game.BullseyeRuling) error {
	if owner == m.owner && d.Validate() == nil && d.Actor == m.actor && d.Location == m.from && d.Revision == "cone" && d.Lantern == m.to && reflect.DeepEqual(d.Inside, []uuid.UUID{m.actor}) {
		m.writes = append(m.writes, "cone")
	}
	return nil
}
func TestTUIBullseyeOwner(t *testing.T) {
	m := &bullseyeMock{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.send("/gm bullseye 1 2")
	u.send("/confirm-gm")
	if len(m.writes) != 0 {
		t.Fatal("unknown target")
	}
	u.send("/gm bullseye 1 1")
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel")
	}
	u.send("/gm bullseye 1 1")
	u.send("/confirm-gm")
	if !reflect.DeepEqual(m.writes, []string{"cone"}) {
		t.Fatal(m.writes)
	}
}
