package tui

import (
	"context"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type faithPublicRecipientMock struct {
	faithMock
	target uuid.UUID
}

func (m *faithPublicRecipientMock) PreviewFaithAction(ctx context.Context, c, actor uuid.UUID, end bool) (*game.ActionPreview, error) {
	p, err := m.faithMock.PreviewFaithAction(ctx, c, actor, end)
	if !end {
		p.Targets = append(p.Targets, game.ActionTarget{ID: m.target, Label: "Disclosed guard"})
	}
	return p, err
}
func TestTUIFaithPublicRecipientUsesSharedPreview(t *testing.T) {
	m := &faithPublicRecipientMock{target: uuid.New()}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	actor := uuid.New()
	send("/faith " + actor.String() + " " + uuid.NewString())
	if a.faithRequest != nil {
		t.Fatal("unlisted recipient crossed trusted client")
	}
	send("/faith " + actor.String() + " " + m.target.String())
	if a.faithRequest == nil || a.faithRequest.TargetID != m.target || len(m.requests) != 0 {
		t.Fatal("preview changed recipient or wrote")
	}
	send("/cancel-faith")
	send("/faith " + actor.String() + " " + m.target.String())
	send("/confirm-faith")
	if len(m.requests) != 1 || m.requests[0].TargetID != m.target {
		t.Fatal("selected recipient not confirmed")
	}
}
