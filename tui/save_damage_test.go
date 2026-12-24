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

type saveDamageMock struct {
	tacticalMock
	declared bool
	previews int
}

func (m *saveDamageMock) PreviewSaveDamage(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	m.previews++
	if !m.declared {
		return &game.ActionPreview{Reason: "No declared effect to save against."}, nil
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "save", Intent: game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1"}, Options: []string{"Dexterity saving throw for half.", "Evasion: a success takes no damage."}}, nil
}

func TestTUISaveDamagePreviewCancelConfirmAndRetry(t *testing.T) {
	m := &saveDamageMock{}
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
		view := strings.Join(strings.Fields(a.narrativeView().View()), " ")
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q:\n%s", want, a.narrativeView().View())
		}
	}
	send("/confirm-saving-throw")
	send("/saving-throw")
	shows("No declared effect to save against.")
	m.declared = true
	// No die, damage or halving can be typed, and none reaches the model.
	for _, bad := range []string{"/saving-throw 20", "/saving-throw dexterity", "/confirm-saving-throw 5", "/cancel-saving-throw now"} {
		send(bad)
		if a.saveDamageRequest != nil || m.previews != 1 || len(m.requests) != 0 {
			t.Fatalf("%q prepared or sent: %d %v", bad, m.previews, m.requests)
		}
	}
	send("/saving-throw")
	shows("Evasion: a success takes no damage.")
	if a.saveDamageRequest == nil || a.saveDamageRequest.Intent.EntryID != "s1" {
		t.Fatalf("no pending request: %+v", a.saveDamageRequest)
	}
	first := a.saveDamageRequest.ActionID
	send("/saving-throw")
	shows("Confirm/retry or cancel the pending saving throw first.")
	send("/cancel-saving-throw")
	shows("The effect stays declared.")
	if a.saveDamageRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel wrote")
	}
	send("/saving-throw")
	if a.saveDamageRequest.ActionID == first {
		t.Fatal("a new preview reused the dismissed action ID")
	}
	send("/confirm-saving-throw")
	shows("retries the same action ID")
	m.fail = false
	send("/confirm-saving-throw")
	if len(m.requests) != 2 || m.requests[0].ActionID != m.requests[1].ActionID || a.saveDamageRequest != nil {
		t.Fatalf("retry: %+v", m.requests)
	}
}

func (m *saveDamageMock) PreviewFailedSave(_ context.Context, _ uuid.UUID, choice string) (*game.ActionPreview, error) {
	m.previews++
	return &game.ActionPreview{Available: true, ExpectedRevision: "failed", Intent: game.ActionIntent{Kind: srd521.FailedSaveChoice, EntryID: choice}, Options: []string{"Your dexterity saving throw failed: total 10 against DC 15. Indomitable rerolls it."}}, nil
}

func TestTUIFailedSaveChoice(t *testing.T) {
	m := &saveDamageMock{declared: true}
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
	// Only the three choice words are accepted; nothing else reaches the engine.
	for _, bad := range []string{"/saving-throw reroll", "/saving-throw indomitable 20", "/confirm-saving-throw indomitable"} {
		send(bad)
		if a.saveDamageRequest != nil || m.previews != 0 {
			t.Fatalf("%q prepared: %d", bad, m.previews)
		}
	}
	send("/saving-throw indomitable")
	if a.saveDamageRequest == nil || a.saveDamageRequest.Intent.Kind != srd521.FailedSaveChoice || a.saveDamageRequest.Intent.EntryID != srd521.FailedSaveIndomitable {
		t.Fatalf("request: %+v", a.saveDamageRequest)
	}
	if view := strings.Join(strings.Fields(a.narrativeView().View()), " "); !strings.Contains(view, "Indomitable rerolls it.") {
		t.Fatalf("view: %s", view)
	}
	send("/confirm-saving-throw")
	if len(m.requests) != 1 || m.requests[0].Intent.EntryID != srd521.FailedSaveIndomitable || a.saveDamageRequest != nil {
		t.Fatalf("confirm: %+v", m.requests)
	}
	// Boon of Fate's Improve Fate is one more choice word (#397).
	send("/saving-throw boon-of-fate")
	send("/confirm-saving-throw")
	if len(m.requests) != 2 || m.requests[1].Intent.EntryID != srd521.FailedSaveFate {
		t.Fatalf("improve fate: %+v", m.requests)
	}
	// So is a Ring of Evasion.
	send("/saving-throw ring-of-evasion")
	send("/confirm-saving-throw")
	if len(m.requests) != 3 || m.requests[2].Intent.EntryID != srd521.FailedSaveRing {
		t.Fatalf("ring of evasion: %+v", m.requests)
	}
}
