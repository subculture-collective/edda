package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type guardiansMock struct {
	tacticalMock
	targets []game.ActionTarget
	intents []game.ActionIntent
	blocked string
}

func (m *guardiansMock) PreviewSpiritGuardians(_ context.Context, _ uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	m.intents = append(m.intents, intent)
	if intent.EntryID == srd521.SpiritGuardiansIncludeCaster {
		return &game.ActionPreview{Intent: intent, Reason: srd521.SpiritGuardiansCasterReason}, nil
	}
	if m.blocked != "" {
		return &game.ActionPreview{Intent: intent, Reason: m.blocked}, nil
	}
	preview := &game.ActionPreview{Available: true, ExpectedRevision: "guardians", Intent: intent, Options: []string{"Training construct ends this turn inside the Emanation."}}
	if intent.EntryID == srd521.SpiritGuardians {
		preview.Targets, preview.Options = m.targets, []string{"Spirit Guardians; one slot."}
	}
	return preview, nil
}

func TestTUISpiritGuardiansDesignationMovementCancelAndRetry(t *testing.T) {
	m := &guardiansMock{targets: []game.ActionTarget{{ID: uuid.New(), Label: "Training construct (known creature)"}, {ID: uuid.New(), Label: "Include yourself in the area", UnavailableReason: srd521.SpiritGuardiansCasterReason}}}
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
	send("/confirm-spirit-guardians")
	send("/spirit-guardians 3")
	shows("1. Training construct")
	shows("unavailable: Including yourself is unavailable")
	for _, bad := range []string{"/spirit-guardians", "/spirit-guardians x", "/spirit-guardians 3 0", "/spirit-guardians 3 1 1", "/spirit-guardians 3 9", "/spirit-guardians 3 2", "/guardians", "/guardians start-turn", "/guardians approach now"} {
		send(bad)
		if a.guardiansRequest != nil {
			t.Fatalf("%q prepared an action", bad)
		}
	}
	send("/spirit-guardians include-self")
	if a.guardiansRequest != nil || m.intents[len(m.intents)-1].EntryID != srd521.SpiritGuardiansIncludeCaster {
		t.Fatal("including the caster prepared a cast")
	}
	send("/spirit-guardians 4 1")
	shows("Unaffected: Training construct")
	send("/cancel-spirit-guardians")
	if a.guardiansRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/spirit-guardians 3 none")
	send("/confirm-spirit-guardians")
	if a.guardiansRequest == nil || len(m.requests) != 1 || len(m.requests[0].TargetIDs) != 0 || m.requests[0].Intent.SlotLevel != 3 {
		t.Fatalf("cast request: %+v", m.requests)
	}
	// The uncertain request holds new previews until it is retried.
	previews := len(m.intents)
	send("/guardians approach")
	if len(m.intents) != previews {
		t.Fatal("a pending request was replaced")
	}
	m.fail = false
	send("/confirm-spirit-guardians")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.guardiansRequest != nil {
		t.Fatal("retry identity changed")
	}
	for command, kind := range map[string]string{"approach": combat.EncounterApproach, "retreat": combat.EncounterRetreat, "move": combat.EncounterMove, "end-turn": combat.EncounterEndTurn, "decline": combat.EncounterDecline} {
		send("/guardians " + command)
		if a.guardiansRequest == nil || a.guardiansRequest.Intent.Kind != kind || a.guardiansRequest.TargetIDs != nil {
			t.Fatalf("%s: %+v", command, a.guardiansRequest)
		}
		send("/confirm-spirit-guardians")
		if a.guardiansRequest != nil {
			t.Fatalf("%s not confirmed", command)
		}
	}
	m.blocked = "Another effect would resolve at the same moment."
	send("/guardians end-turn")
	shows("Another effect would resolve at the same moment.")
	if a.guardiansRequest != nil {
		t.Fatal("blocked action prepared")
	}
}
