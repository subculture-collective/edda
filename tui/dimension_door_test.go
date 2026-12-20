package tui

import (
	"context"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type dimensionRulingMock struct {
	rulingMock
	view                                      *game.DoorSceneView
	offer                                     *srd521.DimensionDoorRuling
	consentActor, consentCaster, consentOffer uuid.UUID
	willing                                   bool
}

func (m *dimensionRulingMock) RulingScene(ctx context.Context, c, o, a uuid.UUID) (*game.RulingScene, error) {
	s, err := m.rulingMock.RulingScene(ctx, c, o, a)
	if err == nil {
		s.DimensionDoor = m.view
	}
	return s, err
}
func (m *dimensionRulingMock) DeclareDimensionDoor(_ context.Context, _, _ uuid.UUID, r srd521.DimensionDoorRuling) (uuid.UUID, error) {
	m.offer = &r
	return uuid.New(), nil
}
func (m *dimensionRulingMock) ConsentDimensionDoor(_ context.Context, _, _, actor, caster, offer uuid.UUID, willing bool) error {
	m.consentActor, m.consentCaster, m.consentOffer, m.willing = actor, caster, offer, willing
	return nil
}

func TestTUIDimensionDoorRulingAndConsent(t *testing.T) {
	m := &dimensionRulingMock{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}}
	companion, arrival := uuid.New(), uuid.New()
	m.view = &game.DoorSceneView{Revision: "measured", Destinations: []game.RulingExit{{ID: m.to, Name: "Ruled point"}, {ID: arrival, Name: "Adjacent spot"}}, Companions: []game.RulingExit{{ID: companion, Name: "Companion"}}}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.shows("Door point 1: Ruled point")
	u.send("/gm dimension-door 1 mapped 0,0,-501 free")
	u.send("/confirm-gm")
	if m.offer != nil {
		t.Fatal("accepted 501 feet")
	}
	cmd := "/gm dimension-door 1 mapped 0,0,-200 free 1 3,4,0 2 5,0,0 free"
	u.send(cmd)
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if m.offer != nil {
		t.Fatal("cancel recorded offer")
	}
	u.send(cmd)
	u.send("/confirm-gm")
	if x := m.offer; x == nil || x.Companion == nil || x.Companion.Actor != companion || x.Companion.Arrival != arrival || x.Offset[2] != -200 || x.Revision != "measured" {
		t.Fatalf("wrong map: %+v", x)
	}
	caster, offer := uuid.New(), uuid.New()
	m.view = &game.DoorSceneView{Incoming: []game.DoorInvitation{{ID: offer, Caster: caster, Label: "Other caster", Arrival: "Adjacent spot"}}}
	u.send("/gm")
	u.shows("Offer 1 from Other caster")
	u.send("/gm dimension-consent 1 accept")
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if m.consentActor != uuid.Nil {
		t.Fatal("cancel consent wrote")
	}
	u.send("/gm dimension-consent 1 accept")
	u.send("/confirm-gm")
	if m.consentActor != m.actor || m.consentCaster != caster || m.consentOffer != offer || !m.willing {
		t.Fatal("wrong independent TUI response")
	}
}

func TestTUIDimensionDoorDeferredArrivalRuling(t *testing.T) {
	m := &dimensionRulingMock{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}}
	object := uuid.New()
	m.view = &game.DoorSceneView{Revision: "measured", Destinations: []game.RulingExit{{ID: m.to, Name: "Ruled point"}}}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.shows("resolve:full:IDS")
	u.send("/gm dimension-door 1 mapped 0,0,-200 resolve:full:")
	u.send("/confirm-gm")
	if m.offer != nil {
		t.Fatal("complete without exact object")
	}
	cmd := "/gm dimension-door 1 mapped 0,0,-200 resolve:full:" + object.String()
	u.send(cmd)
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if m.offer != nil {
		t.Fatal("cancel recorded private map")
	}
	u.send(cmd)
	u.send("/confirm-gm")
	if r := m.offer; r == nil || r.Free != nil || r.Fill == nil || r.Fill.Complete == nil || !*r.Fill.Complete ||
		len(r.Fill.Objects) != 1 || r.Fill.Objects[0] != object {
		t.Fatalf("wrong private survey: %+v", r)
	}
}
