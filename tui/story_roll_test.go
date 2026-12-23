package tui

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type rollMock struct {
	tacticalMock
	waiting bool
	actor   uuid.UUID
}

func (m *rollMock) PreviewAskedCheck(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	if !m.waiting {
		return &game.ActionPreview{Reason: "The story isn't waiting for a roll."}, nil
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "beam", Modifier: &srd521.Value{Value: 3},
		Intent: game.ActionIntent{ActorID: m.actor, Kind: srd521.SavingThrow, Ability: "dexterity"}}, nil
}

func TestTUIRollsTheAskedCheck(t *testing.T) {
	m := &rollMock{actor: uuid.New()}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	update := func(msg tea.Msg) tea.Cmd {
		model, cmd := a.Update(msg)
		a = model.(App)
		return cmd
	}
	update(tea.WindowSizeMsg{Width: 200, Height: 60})
	send := func(input string) {
		t.Helper()
		if cmd := update(narrative.SubmitMsg{Input: input}); cmd != nil {
			update(cmd())
		}
	}
	shows := func(want string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), want) {
			t.Fatalf("missing %q:\n%s", want, a.narrativeView().View())
		}
	}

	send("/confirm-roll")
	shows("When the story asks for a check, use /roll")
	send("/roll")
	shows("isn't waiting for a roll")

	// The request appears once the narration that leads to it is complete.
	m.waiting = true
	update(turnProcessedMsg{result: &engine.TurnResult{Narrative: "The beam cracks.", AppliedToolCalls: []engine.AppliedToolCall{
		{Tool: domain.RequestCheckTool, Result: json.RawMessage(`{"kind":"saving-throw","ability":"dexterity","dc":13,"reason":"Dodge the falling beam."}`)},
	}}})
	if strings.Contains(a.narrativeView().View(), "Dodge the falling beam") {
		t.Fatal("the request came before its narration")
	}
	update(narrativeStreamDoneMsg{})
	shows("Dexterity saving throw: Dodge the falling beam. Type /roll to prepare it")
	if strings.Contains(a.narrativeView().View(), "13") {
		t.Fatal("the DC was shown")
	}

	send("/roll")
	shows("Preview only: Dexterity saving throw at +3. /confirm-roll")
	send("/cancel-roll")
	if a.rollRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/roll")
	send("/confirm-roll")
	if a.rollRequest == nil || len(m.requests) != 1 {
		t.Fatal("uncertain request lost")
	}
	m.fail = false
	send("/confirm-roll")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.rollRequest != nil || m.requests[0].TargetID != m.actor {
		t.Fatalf("retry identity changed: %+v", m.requests)
	}

	send("/rol")
	shows(`Nothing was sent: "/rol" is not a command.`)
	if len(m.inputs) != 0 {
		t.Fatalf("a mistyped command reached the story: %q", m.inputs)
	}
}
