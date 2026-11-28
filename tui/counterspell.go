package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type counterspellEngine interface {
	PreviewCounterspell(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

type counterspellPreparedMsg struct {
	preview *game.ActionPreview
	err     error
}

type counterspellConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

const counterspellUsage = "While a casting attempt is pending, use /counterspell react or /counterspell decline; then /confirm-counterspell or /cancel-counterspell."

// updateCounterspell handles the decision on a pending casting attempt. It
// reports whether the message belonged to it.
func (a *App) updateCounterspell(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case counterspellPreparedMsg:
		a.turnBusy = false
		if msg.err != nil || msg.preview == nil {
			a.systemSay("The Counterspell decision is unavailable for this campaign.")
			return nil, true
		}
		if !msg.preview.Available {
			// The reason can end with an /as command to copy.
			a.systemSay(msg.preview.Reason + "\n" + counterspellUsage)
			return nil, true
		}
		a.counterspellRequest = &engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: msg.preview.ExpectedRevision, Intent: msg.preview.Intent}
		a.systemSay("Preview only: " + strings.Join(msg.preview.Options, " ") + " /confirm-counterspell to commit; /cancel-counterspell to dismiss.")
		return nil, true
	case counterspellConfirmedMsg:
		a.turnBusy = false
		text := "Delivery uncertain; /confirm-counterspell retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.counterspellRequest = nil
			text = "Action changed; preview the decision again."
		}
		if msg.err == nil && msg.result != nil {
			a.counterspellRequest = nil
			text = msg.result.Narrative
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(msg.Input)
		if len(fields) == 0 || !slices.Contains([]string{"/counterspell", "/confirm-counterspell", "/cancel-counterspell"}, fields[0]) {
			return nil, false
		}
		return a.submitCounterspell(fields), true
	}
	return nil, false
}

func (a *App) submitCounterspell(fields []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(counterspellEngine)
	if !ok {
		return nil
	}
	choose := fields[0] == "/counterspell"
	if (choose && (len(fields) != 2 || (fields[1] != "react" && fields[1] != "decline"))) || (!choose && len(fields) != 1) {
		a.systemSay(counterspellUsage)
		return nil
	}
	ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
	switch fields[0] {
	case "/cancel-counterspell":
		a.counterspellRequest = nil
		a.systemSay("Decision dismissed; the casting attempt is still pending.")
		return nil
	case "/confirm-counterspell":
		if a.counterspellRequest == nil {
			a.systemSay(counterspellUsage)
			return nil
		}
		request := *a.counterspellRequest
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return counterspellConfirmedMsg{result, err}
		}
	}
	if a.counterspellRequest != nil {
		a.systemSay("Confirm/retry or cancel the previewed decision first.")
		return nil
	}
	a.turnBusy = true
	choice := fields[1]
	return func() tea.Msg {
		preview, err := se.PreviewCounterspell(ctx, campaign, choice)
		return counterspellPreparedMsg{preview, err}
	}
}
