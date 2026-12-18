package tui

import (
	"context"
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	"github.com/google/uuid"
)

type sphereRulingMock struct{ rulingMock }

func (m *sphereRulingMock) RulingScene(ctx context.Context, c, owner, actor uuid.UUID) (*game.RulingScene, error) {
	s, err := m.rulingMock.RulingScene(ctx, c, owner, actor)
	if err != nil {
		return nil, err
	}
	s.FlamingSphereRevision = "sphere"
	s.FlamingSphereObjects = []game.RulingExit{{ID: m.to, Name: "Dry crate"}}
	s.FlamingSphereTargets = []game.RulingExit{{ID: m.actor, Name: "Known rival"}}
	return s, nil
}
func (m *sphereRulingMock) DeclareFlamingSphere(_ context.Context, _, owner uuid.UUID, d game.FlamingSphereRuling) error {
	if owner == m.owner && d.Validate() == nil && d.Actor == m.actor && d.Location == m.from && d.Revision == "sphere" && *d.Distance == 60 && d.Diameter == 5 && reflect.DeepEqual(d.Contacts, []uuid.UUID{m.to}) && reflect.DeepEqual(d.LightTargets, []game.SphereLightTarget{{ID: m.actor, Distance: 20}}) {
		m.writes = append(m.writes, "sphere")
	}
	return nil
}
func TestTUIFlamingSphereOwnerAndSpellRetry(t *testing.T) {
	m := &sphereRulingMock{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.send("/gm flaming-sphere 61 contact=1 light=1:20")
	u.send("/confirm-gm")
	if len(m.writes) != 0 {
		t.Fatal("invalid range committed")
	}
	u.send("/gm flaming-sphere 60 contact=1 light=1:20")
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel committed")
	}
	u.send("/gm flaming-sphere 60 contact=1 light=1:20")
	u.send("/confirm-gm")
	if !reflect.DeepEqual(m.writes, []string{"sphere"}) {
		t.Fatal(m.writes)
	}
	target := uuid.New()
	cast := &spellMock{max: 1, targets: []game.ActionTarget{{ID: target, Label: "Ruled ground"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), cast, nil)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/spell flaming-sphere slot=2 1")
	send("/cancel-spell")
	if len(cast.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spell flaming-sphere slot=2 1")
	cast.fail = true
	send("/confirm-spell")
	cast.fail = false
	send("/confirm-spell")
	if len(cast.requests) != 2 || !reflect.DeepEqual(cast.requests[0], cast.requests[1]) || cast.requests[0].Intent.EntryID != srd521.FlamingSphereSpell || cast.requests[0].Intent.SlotLevel != 2 {
		t.Fatal(cast.requests)
	}
}
