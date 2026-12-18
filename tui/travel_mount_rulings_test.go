package tui

import (
	"context"
	"errors"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"reflect"
	"testing"
)

type mountRuleMock struct {
	rulingMock
	animal, horse       uuid.UUID
	bound, rested, fail bool
	requests            []game.MountDeclaration
}

func (m *mountRuleMock) RulingScene(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.RulingScene, error) {
	s, err := m.rulingMock.RulingScene(ctx, campaign, owner, actor)
	if err != nil {
		return nil, err
	}
	p := &game.MountPlan{Revision: "mount-rev", Animals: []game.MountChoiceView{{ID: m.animal, Name: "Owned mount"}}, Horses: []game.MountChoiceView{{ID: m.horse, Name: "Living horse"}}, CanRest: m.bound, RestVerified: m.rested}
	if m.bound {
		p.Binding = &game.MountBinding{Animal: m.animal, Horse: m.horse}
	}
	s.TravelMount = p
	return s, nil
}
func (m *mountRuleMock) DeclareTravelMount(_ context.Context, _, owner uuid.UUID, d game.MountDeclaration) (*game.MountReceipt, error) {
	m.requests = append(m.requests, d)
	if m.fail {
		return nil, errors.New("delivery")
	}
	if d.Kind == "bind" {
		m.bound = true
	} else {
		m.rested = true
	}
	return &game.MountReceipt{Reason: "Actual mount " + d.Kind + " saved."}, nil
}
func TestTUITravelMountRuling(t *testing.T) {
	m := &mountRuleMock{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, animal: uuid.New(), horse: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.shows("Mount animal 1: Owned mount")
	u.send("/gm mount-bind 1 1 same-mount")
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if len(m.requests) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/gm mount-bind 1 1 same-mount")
	m.fail = true
	u.send("/confirm-gm")
	u.shows("Retry /confirm-gm")
	m.fail = false
	u.send("/confirm-gm")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Event == uuid.Nil {
		t.Fatal("bind replay")
	}
	u.send("/gm")
	u.shows("/gm mount-rest uninterrupted")
	u.send("/gm mount-rest uninterrupted")
	u.send("/confirm-gm")
	if len(m.requests) != 3 || m.requests[2].Kind != "rest" || m.requests[2].Uninterrupted == nil || !*m.requests[2].Uninterrupted {
		t.Fatal("rest owner request")
	}
	u.send("/gm")
	u.shows("Actual mount Short Rest recorded")
}
