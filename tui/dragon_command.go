package tui

import (
	"context"
	"errors"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type dragonCommandEngine interface {
	PreviewDragonCommand(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

type dragonCommandPreparedMsg struct {
	preview *game.ActionPreview
	err     error
}

type dragonCommandConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

// updateDragonCommand keeps an owner command separate from casting. The
// server decides whether the active spirit, current foe and ruled breath cone
// make the command available.
func (a *App) updateDragonCommand(msg tea.Msg) (tea.Cmd, bool) {
	switch message := msg.(type) {
	case dragonCommandPreparedMsg:
		a.turnBusy = false
		if message.err != nil || message.preview == nil {
			a.systemSay("Draconic Spirit command is unavailable.")
			return nil, true
		}
		if !message.preview.Available {
			a.systemSay(message.preview.Reason)
			return nil, true
		}
		a.dragonCommandRequest = &engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: message.preview.ExpectedRevision, Intent: message.preview.Intent}
		a.systemSay(strings.Join(message.preview.Options, " ") + " Use /confirm-dragon-command or /cancel-dragon-command.")
		return nil, true
	case dragonCommandConfirmedMsg:
		a.turnBusy = false
		text := "Delivery uncertain. Use /confirm-dragon-command to retry the same action."
		if errors.Is(message.err, engine.ErrActionRefresh) {
			a.dragonCommandRequest = nil
			text = "The action changed. Preview the Draconic Spirit command again."
		}
		if message.err == nil && message.result != nil {
			a.dragonCommandRequest = nil
			text = message.result.Narrative
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(message.Input)
		if len(fields) == 0 || !strings.HasPrefix(fields[0], "/") || !map[string]bool{"/dragon-command": true, "/confirm-dragon-command": true, "/cancel-dragon-command": true}[fields[0]] {
			return nil, false
		}
		if a.turnBusy {
			return nil, true
		}
		engine, ok := a.engine.(dragonCommandEngine)
		if !ok {
			return nil, true
		}
		command := fields[0]
		if command == "/cancel-dragon-command" {
			if len(fields) != 1 {
				a.systemSay("Use /cancel-dragon-command.")
				return nil, true
			}
			a.dragonCommandRequest = nil
			a.systemSay("Draconic Spirit command dismissed.")
			return nil, true
		}
		if command == "/confirm-dragon-command" {
			if len(fields) != 1 || a.dragonCommandRequest == nil {
				a.systemSay("Use /dragon-command attack or /dragon-command dodge first.")
				return nil, true
			}
			request := *a.dragonCommandRequest
			a.turnBusy = true
			return func() tea.Msg {
				result, err := engine.ConfirmAction(a.ctx, db.FromPgUUID(a.campaign.ID), request)
				return dragonCommandConfirmedMsg{result: result, err: err}
			}, true
		}
		if len(fields) != 2 || (fields[1] != "attack" && fields[1] != "dodge") {
			a.systemSay("Use /dragon-command attack or /dragon-command dodge.")
			return nil, true
		}
		if a.dragonCommandRequest != nil {
			a.systemSay("Confirm/retry or cancel the pending Draconic Spirit command first.")
			return nil, true
		}
		choice := fields[1]
		a.turnBusy = true
		return func() tea.Msg {
			preview, err := engine.PreviewDragonCommand(a.ctx, db.FromPgUUID(a.campaign.ID), choice)
			return dragonCommandPreparedMsg{preview: preview, err: err}
		}, true
	}
	return nil, false
}
