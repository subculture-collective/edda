package tui

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type venomousSnakeBiteMock struct{ guardiansMock }

func (m *venomousSnakeBiteMock) ConfirmAction(_ context.Context, _ uuid.UUID, r engine.PreparedAction) (*engine.TurnResult, error) {
	m.requests = append(m.requests, r)
	if m.fail {
		return nil, errors.New("lost response")
	}
	return &engine.TurnResult{ActionID: r.ActionID, Narrative: "Bite: hit (d20 18 + 4 = 22), 12 damage total (6 piercing + 6 poison rolled)."}, nil
}

func TestTUIVenomousSnakeBiteIsSavedTurnResult(t *testing.T) {
	m := &venomousSnakeBiteMock{}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/guardians end-turn")
	if a.guardiansRequest == nil || a.guardiansRequest.Intent.Kind != combat.EncounterEndTurn || strings.Contains(a.narrativeView().View(), "Bite:") {
		t.Fatal("preview exposed outcome")
	}
	send("/cancel-spirit-guardians")
	if a.guardiansRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/guardians end-turn")
	m.fail = true
	send("/confirm-spirit-guardians")
	m.fail = false
	send("/confirm-spirit-guardians")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || !strings.Contains(a.narrativeView().View(), "6 piercing + 6 poison") {
		t.Fatal(a.narrativeView().View())
	}
}
