package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type slowedSpellMock struct{ spellMock }

func (m *slowedSpellMock) ConfirmAction(ctx context.Context, campaign uuid.UUID, request engine.PreparedAction) (*engine.TurnResult, error) {
	result, err := m.spellMock.ConfirmAction(ctx, campaign, request)
	if err == nil {
		result.Narrative = "Slow: your gestures are too slow (d100 25, 25 or less fails); the spell fails and nothing is refunded."
	}
	return result, err
}

func TestTUISlowCastCancelAndRetryShowsExactFailure(t *testing.T) {
	foe := uuid.New()
	m := &slowedSpellMock{spellMock: spellMock{targets: []game.ActionTarget{{ID: foe, Label: "Foe"}}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 180, Height: 60})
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
	send("/spell fire-bolt 1")
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancellation committed a cast")
	}
	send("/spell fire-bolt 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != foe {
		t.Fatalf("retry did not keep the exact request: %+v", m.requests)
	}
	text := a.narrativeView().View()
	if !strings.Contains(text, "d100 25") || !strings.Contains(text, "nothing is refunded") {
		t.Fatalf("did not show the exact casting receipt: %s", text)
	}
}
