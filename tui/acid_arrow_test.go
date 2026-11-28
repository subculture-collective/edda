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

type acidArrowMock struct {
	tacticalMock
	target   uuid.UUID
	blocked  string
	previews int
}

func (m *acidArrowMock) PreviewAcidArrow(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	m.previews++
	if m.blocked != "" {
		return &game.ActionPreview{Reason: m.blocked}, nil
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "arrow", Intent: game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.AcidArrowSpell, SlotLevel: 2}, Targets: []game.ActionTarget{{ID: m.target, Label: "Construct"}}, Options: []string{"Acid Arrow."}}, nil
}

func TestTUIAcidArrowPreviewCancelConfirmAndRetry(t *testing.T) {
	m := &acidArrowMock{target: uuid.New(), blocked: "Needs an active encounter."}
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
	send("/confirm-acid-arrow")
	send("/acid-arrow")
	if a.acidArrowRequest != nil || !strings.Contains(a.narrativeView().View(), "Needs an active encounter.") {
		t.Fatal(a.narrativeView().View())
	}
	m.blocked = ""
	send("/acid-arrow 3")
	if a.acidArrowRequest != nil || m.previews != 1 {
		t.Fatal("an argument prepared a cast")
	}
	send("/acid-arrow")
	send("/cancel-acid-arrow")
	if a.acidArrowRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/acid-arrow")
	send("/confirm-acid-arrow")
	if a.acidArrowRequest == nil || len(m.requests) != 1 || m.requests[0].TargetID != m.target || m.requests[0].Intent.SlotLevel != 2 {
		t.Fatalf("uncertain request: %+v", m.requests)
	}
	m.fail = false
	send("/confirm-acid-arrow")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.acidArrowRequest != nil {
		t.Fatal("retry identity changed")
	}
}
