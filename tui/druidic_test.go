package tui

import (
	"context"
	"errors"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"github.com/google/uuid"
)

type druidicMock struct {
	explorationMock
	actor, owner uuid.UUID
	known, fail  bool
	calls        []engine.DruidicRequest
}

func (m *druidicMock) CurrentDruidicActor(context.Context, uuid.UUID) (uuid.UUID, error) {
	return m.actor, nil
}
func (m *druidicMock) PreviewDruidic(_ context.Context, _, owner, actor uuid.UUID) (engine.DruidicPreview, error) {
	if owner != m.owner || actor != m.actor {
		return engine.DruidicPreview{}, engine.ErrRulingNotFound
	}
	if m.known {
		return engine.DruidicPreview{Revision: "private", Known: true, Text: []string{"Hidden mark"}}, nil
	}
	return engine.DruidicPreview{Revision: "private"}, nil
}
func (m *druidicMock) ConfirmDruidic(_ context.Context, _, owner uuid.UUID, r engine.DruidicRequest) (engine.DruidicReceipt, error) {
	if owner != m.owner || r.Actor != m.actor {
		return engine.DruidicReceipt{}, engine.ErrRulingNotFound
	}
	m.calls = append(m.calls, r)
	if m.fail {
		return engine.DruidicReceipt{}, errors.New("response lost")
	}
	return engine.DruidicReceipt{ID: r.ID, Presence: r.Kind == "search", Written: r.Kind == "write"}, nil
}
func TestTUIDruidicPrivacyAndExactRetry(t *testing.T) {
	m := &druidicMock{owner: uuid.New(), actor: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/druidic write Secret attempt")
	u.send("/confirm-druidic")
	if len(m.calls) != 0 {
		t.Fatal("nonknower wrote")
	}
	u.send("/druidic search")
	u.send("/cancel-druidic")
	u.send("/confirm-druidic")
	if len(m.calls) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/druidic search")
	m.fail = true
	u.send("/confirm-druidic")
	m.fail = false
	u.send("/confirm-druidic")
	if len(m.calls) != 2 || m.calls[0] != m.calls[1] {
		t.Fatal("retry changed search")
	}
	u.shows("You spot Druidic writing.")
	m.known = true
	u.send("/druidic")
	u.shows("Hidden mark")
	u.send("/druidic write Next mark")
	u.send("/confirm-druidic")
	if len(m.calls) != 3 || m.calls[2].Text != "Next mark" {
		t.Fatal("exact inscription missing")
	}
}
