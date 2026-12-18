package tui

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"strings"
	"testing"
)

func TestTUIRangerDeftChoice(t *testing.T) {
	entry := "deft-explorer/athletics/language-elvish/language-sylvan"
	m := &creationChoiceMock{choices: []srd521.CreationChoice{{Kind: srd521.ChooseRangerDeft, EntryID: entry, Label: "Expertise in Athletics and languages Elvish and Sylvan"}}, results: []string{"Select one skill and two languages."}}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/choices")
	if !strings.Contains(a.narrativeView().View(), entry) {
		t.Fatal("choice not discoverable")
	}
	send("/choose " + entry)
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.Intent.Kind != srd521.ChooseRangerDeft {
		t.Fatal("missing preview")
	}
	send("/cancel-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("cancel kept request")
	}
	send("/choose " + entry)
	id := a.creationChoiceRequest.ActionID
	send("/confirm-choice")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.ActionID != id {
		t.Fatal("lost retry")
	}
	m.fail = false
	send("/confirm-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("confirmed request kept")
	}
}
