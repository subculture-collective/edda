package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type counterspellMock struct {
	tacticalMock
	choices []string
}

func (m *counterspellMock) PreviewCounterspell(_ context.Context, _ uuid.UUID, choice string) (*game.ActionPreview, error) {
	m.choices = append(m.choices, choice)
	kind := map[string]string{"react": srd521.CounterspellReact, "decline": srd521.CounterspellDecline}[choice]
	return &game.ActionPreview{Available: true, ExpectedRevision: "attempt", Intent: game.ActionIntent{Kind: kind, EntryID: "attempt"}, Options: []string{"Choice: " + choice + "."}}, nil
}

func TestTUICounterspellDecisionCancelConfirmAndRetry(t *testing.T) {
	m := &counterspellMock{}
	m.fail = true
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
	send("/confirm-counterspell")
	for _, bad := range []string{"/counterspell", "/counterspell maybe", "/counterspell react now"} {
		send(bad)
	}
	if len(m.choices) != 0 || len(m.requests) != 0 {
		t.Fatal("malformed command reached the engine")
	}
	send("/counterspell react")
	if !strings.Contains(a.narrativeView().View(), "Choice: react.") {
		t.Fatal(a.narrativeView().View())
	}
	send("/cancel-counterspell")
	if a.counterspellRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/counterspell decline")
	send("/confirm-counterspell")
	if a.counterspellRequest == nil || len(m.requests) != 1 || m.requests[0].Intent.Kind != srd521.CounterspellDecline || m.requests[0].Intent.EntryID != "attempt" {
		t.Fatalf("uncertain request lost: %+v", m.requests)
	}
	m.fail = false
	send("/confirm-counterspell")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.counterspellRequest != nil {
		t.Fatal("retry identity changed")
	}
}
