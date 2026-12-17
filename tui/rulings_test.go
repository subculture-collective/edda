package tui

import (
	"context"
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type rulingMock struct {
	explorationMock
	owner, actor, from, to uuid.UUID
	reads                  int
	writes                 []string
}

func (m *rulingMock) RulingScene(_ context.Context, _, owner, _ uuid.UUID) (*game.RulingScene, error) {
	if owner != m.owner {
		return nil, engine.ErrRulingNotFound
	}
	m.reads++
	return &game.RulingScene{Name: "Mira", Actor: m.actor, Location: &m.from, Exits: []game.RulingExit{{ID: m.to, Name: "Wood"}}}, nil
}
func (m *rulingMock) DeclareDoor(_ context.Context, _, owner uuid.UUID, d game.DoorDeclaration) (uuid.UUID, error) {
	if owner == m.owner && d.Actor == m.actor && d.Location == m.from && d.Name == "Oak gate" && *d.Distance == 5 && !*d.Hidden && !*d.Locked {
		m.writes = append(m.writes, "door")
	}
	return uuid.New(), nil
}
func (m *rulingMock) DeclareRoute(_ context.Context, _, owner, from, to uuid.UUID, raw []byte) (*engine.RouteRuling, error) {
	r, err := game.ParseTravelRoute(raw)
	if err == nil && owner == m.owner && from == m.from && to == m.to && *r.DistanceFeet == 5280 && r.Terrain == "forest" && !*r.GoodRoad && json.Valid(raw) {
		m.writes = append(m.writes, "route")
	}
	return nil, err
}
func (m *rulingMock) DeclareFall(_ context.Context, _, owner, actor uuid.UUID, d game.DeclaredFall) (*game.DeclaredFall, error) {
	if owner == m.owner && actor == m.actor && d.Validate() == nil && d.Landing == "solid" && *d.HeightFeet == 30 {
		m.writes = append(m.writes, "fall")
	}
	return &d, nil
}
func TestTUIOwnerRulings(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(uuid.New())
	u.send("/gm")
	if m.reads != 0 {
		t.Fatal("foreign read")
	}
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.shows("1. Wood")
	for _, bad := range []string{"/gm route 2 1 forest road", "/gm route 1 5280 forest no-road track-known-trail", "/gm route 1 5280 forest no-road search-known-trail 15", "/gm fall 5 acid", "/gm door locked 5 Vault", "/gm door closed -1 Oak"} {
		u.send(bad)
		u.send("/confirm-gm")
	}
	for i, cmd := range []string{"/gm door closed 5 Oak gate", "/gm route 1 5280 forest no-road", "/gm fall 30 solid", "/gm route 1 5280 forest no-road track-known-trail 13"} {
		u.send("/gm")
		u.send(cmd)
		u.shows("Tactical Mind")
		if i == 3 {
			u.shows("DC 13")
		}
		u.send("/cancel-gm")
		u.send("/confirm-gm")
		u.send(cmd)
		if len(m.writes) != i {
			t.Fatal("preview or cancellation wrote")
		}
		u.send("/confirm-gm")
		u.send("/confirm-gm")
		if len(m.writes) != i+1 {
			t.Fatal(cmd, m.writes)
		}
	}
}
