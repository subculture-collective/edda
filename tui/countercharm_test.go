package tui

import (
	"context"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type countercharmMock struct {
	tacticalMock
	previews int
}

func (m *countercharmMock) PreviewCountercharm(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	m.previews++
	return &game.ActionPreview{
		Available:        true,
		ExpectedRevision: "countercharm-trigger",
		Intent:           game.ActionIntent{Kind: srd521.CountercharmAction},
		Options:          []string{"Countercharm rerolls the declared failed Frightened saving throw with Advantage."},
	}, nil
}

func (*countercharmMock) PreviewSaveDamage(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Reason: "No declared effect to save against."}, nil
}

func TestTUICountercharmPreviewCancelRetry(t *testing.T) {
	m := &countercharmMock{}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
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
	shows := func(want string) {
		t.Helper()
		if view := strings.Join(strings.Fields(a.narrativeView().View()), " "); !strings.Contains(view, want) {
			t.Fatalf("missing %q: %s", want, view)
		}
	}

	// Countercharm accepts no caller-supplied creature, condition, DC, or die.
	for _, bad := range []string{"/countercharm target", "/countercharm 20", "/confirm-saving-throw"} {
		send(bad)
		if a.saveDamageRequest != nil || m.previews != 0 || len(m.requests) != 0 {
			t.Fatalf("%q prepared or confirmed Countercharm", bad)
		}
	}

	send("/countercharm")
	shows("Countercharm rerolls the declared failed Frightened saving throw")
	if a.saveDamageRequest == nil || a.saveDamageRequest.Intent.Kind != srd521.CountercharmAction {
		t.Fatalf("Countercharm request=%+v", a.saveDamageRequest)
	}
	first := a.saveDamageRequest.ActionID
	send("/cancel-saving-throw")
	shows("The effect stays declared.")
	if a.saveDamageRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancelling Countercharm wrote an action")
	}

	send("/countercharm")
	if a.saveDamageRequest == nil || a.saveDamageRequest.ActionID == first {
		t.Fatal("new Countercharm preview reused the cancelled action ID")
	}
	request := a.saveDamageRequest.ActionID
	send("/confirm-saving-throw")
	shows("retries the same action ID")
	m.fail = false
	send("/confirm-saving-throw")
	if len(m.requests) != 2 || m.requests[0].ActionID != request || m.requests[1].ActionID != request || a.saveDamageRequest != nil {
		t.Fatalf("Countercharm retry=%+v", m.requests)
	}
}
