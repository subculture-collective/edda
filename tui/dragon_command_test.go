package tui

import (
	"context"
	"reflect"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	"github.com/google/uuid"
)

type dragonCommandMock struct{ tacticalMock }

func (m *dragonCommandMock) PreviewDragonCommand(_ context.Context, _ uuid.UUID, choice string) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "dragon-command", Intent: game.ActionIntent{Kind: "combat-command-dragon", EntryID: choice}, Options: []string{"The commanded Draconic Spirit acts on its next turn."}}, nil
}

func TestTUIDraconicSpiritCommandCancelConfirmAndRetry(t *testing.T) {
	m := &dragonCommandMock{}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, command := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if command != nil {
			model, _ = a.Update(command())
			a = model.(App)
		}
	}
	send("/dragon-command attack")
	if a.dragonCommandRequest == nil || a.dragonCommandRequest.Intent.EntryID != "attack" || len(m.requests) != 0 {
		t.Fatal("attack command was not previewed")
	}
	send("/cancel-dragon-command")
	if a.dragonCommandRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel sent an order")
	}
	send("/dragon-command dodge")
	m.fail = true
	send("/confirm-dragon-command")
	m.fail = false
	send("/confirm-dragon-command")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.dragonCommandRequest != nil || m.requests[0].Intent.EntryID != "dodge" {
		t.Fatalf("retry changed order: %+v", m.requests)
	}
	send("/dragon-command rend")
	if len(m.requests) != 2 || a.dragonCommandRequest != nil {
		t.Fatal("invalid command should not create or send a request")
	}
}
