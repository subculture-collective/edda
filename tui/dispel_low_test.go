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

type dispelSpellMock struct{ spellMock }

func (m *dispelSpellMock) ConfirmAction(ctx context.Context, campaign uuid.UUID, request engine.PreparedAction) (*engine.TurnResult, error) {
	result, err := m.spellMock.ConfirmAction(ctx, campaign, request)
	if err == nil {
		result.Narrative = "Dispel Magic: 2 spell effects ended on this target."
	}
	return result, err
}

func TestTUIDispelLowCancelAndRetryShowsOwnedResult(t *testing.T) {
	foe := uuid.New()
	m := &dispelSpellMock{spellMock: spellMock{targets: []game.ActionTarget{{ID: foe, Label: "Foe"}}}}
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
	send("/spell dispel-magic slot=3 1")
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancellation committed a cast")
	}
	send("/spell dispel-magic slot=3 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != foe || m.requests[0].Intent.SlotLevel != 3 {
		t.Fatalf("retry did not keep the exact request: %+v", m.requests)
	}
	text := a.narrativeView().View()
	if !strings.Contains(text, "2 spell effects ended on this target") {
		t.Fatalf("did not show the exact casting receipt: %s", text)
	}
}

func TestTUIDispelUpcastKeepsSelectedSlotOnRetry(t *testing.T) {
	foe := uuid.New()
	m := &dispelSpellMock{spellMock: spellMock{targets: []game.ActionTarget{{ID: foe, Label: "Foe"}}}}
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
	send("/spell dispel-magic slot=4 1")
	send("/cancel-spell")
	if len(m.requests) != 0 {
		t.Fatal("cancellation committed a cast")
	}
	send("/spell dispel-magic slot=4 1")
	m.fail = true
	send("/confirm-spell")
	m.fail = false
	send("/confirm-spell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != foe || m.requests[0].Intent.SlotLevel != 4 {
		t.Fatalf("retry did not keep the exact request: %+v", m.requests)
	}
	text := a.narrativeView().View()
	if !strings.Contains(text, "2 spell effects ended on this target") {
		t.Fatalf("did not show the exact casting receipt: %s", text)
	}
}
