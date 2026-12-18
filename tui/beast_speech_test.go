package tui

import (
	"context"
	"errors"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"github.com/google/uuid"
)

type beastSpeechMock struct {
	explorationMock
	actor, owner, target uuid.UUID
	fail                 bool
	calls                []engine.BeastSpeechRequest
}

func (m *beastSpeechMock) CurrentBeastSpeechActor(context.Context, uuid.UUID) (uuid.UUID, error) {
	return m.actor, nil
}
func (m *beastSpeechMock) PreviewBeastSpeech(_ context.Context, _, owner, actor uuid.UUID) ([]engine.BeastSpeechChoice, error) {
	if owner != m.owner || actor != m.actor {
		return nil, engine.ErrRulingNotFound
	}
	return []engine.BeastSpeechChoice{{Target: m.target, Name: "Wolf", Revision: "scene", Influence: map[string]string{"animal-handling": "Coax the wolf."}}}, nil
}
func (m *beastSpeechMock) ConfirmBeastSpeech(_ context.Context, _, owner uuid.UUID, q engine.BeastSpeechRequest) (engine.BeastSpeechReceipt, error) {
	if owner != m.owner {
		return engine.BeastSpeechReceipt{}, engine.ErrRulingNotFound
	}
	m.calls = append(m.calls, q)
	if m.fail {
		return engine.BeastSpeechReceipt{}, errors.New("response lost")
	}
	return engine.BeastSpeechReceipt{ID: q.ID, Perceptions: []string{"Tracks at the creek."}}, nil
}
func TestTUIBeastSpeechConfirmAndRetry(t *testing.T) {
	m := &beastSpeechMock{actor: uuid.New(), owner: uuid.New(), target: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/beast-speech")
	u.shows("Coax the wolf.")
	u.send("/beast-speech 1 animal-handling")
	u.send("/cancel-beast-speech")
	u.send("/confirm-beast-speech")
	if len(m.calls) != 0 {
		t.Fatal("canceled conversation committed")
	}
	u.send("/beast-speech 1 animal-handling")
	m.fail = true
	u.send("/confirm-beast-speech")
	m.fail = false
	u.send("/confirm-beast-speech")
	if len(m.calls) != 2 || m.calls[0] != m.calls[1] || m.calls[0].Skill != "animal-handling" || m.calls[0].Target != m.target {
		t.Fatal("retry changed exact conversation")
	}
	u.shows("Tracks at the creek.")
}
