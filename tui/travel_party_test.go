package tui

import (
	"context"
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

type partyMock struct {
	rulingMock
	second, absent uuid.UUID
	declarations   []engine.TravelPartyDeclaration
}

func (m *partyMock) RulingScene(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.RulingScene, error) {
	scene, err := m.rulingMock.RulingScene(ctx, campaign, owner, actor)
	if err != nil {
		return nil, err
	}
	scene.PartyChoices = []game.TravelPartyChoice{{ID: m.actor, Name: "Mira"}, {ID: m.second, Name: "Traveller"}, {ID: m.absent, Name: "Absentee"}}
	return scene, nil
}
func (m *partyMock) DeclareTravelParty(_ context.Context, _, owner uuid.UUID, d engine.TravelPartyDeclaration) (*game.TravelParty, error) {
	if owner != m.owner {
		return nil, engine.ErrRulingNotFound
	}
	m.declarations = append(m.declarations, d)
	return &game.TravelParty{Location: d.Location, Members: d.Members, Revision: uuid.New()}, nil
}
func TestTUITravelPartyRoster(t *testing.T) {
	m := &partyMock{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, second: uuid.New(), absent: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.shows("Traveller 2. Traveller")
	for _, invalid := range []string{"/gm party 2 3", "/gm party 1 1", "/gm party 1 9"} {
		u.send(invalid)
		u.send("/confirm-gm")
	}
	u.send("/gm party 1 2")
	u.shows("Enroll Mira, Traveller")
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if len(m.declarations) != 0 {
		t.Fatal("invalid/cancelled roster written")
	}
	u.send("/gm party 1 2")
	u.send("/confirm-gm")
	u.send("/confirm-gm")
	if len(m.declarations) != 1 || !reflect.DeepEqual(m.declarations[0].Members, []uuid.UUID{m.actor, m.second}) {
		t.Fatalf("declarations %+v", m.declarations)
	}
}
