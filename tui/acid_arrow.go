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

type acidArrowEngine interface {
	PreviewAcidArrow(context.Context, uuid.UUID) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

type acidArrowPreparedMsg struct {
	preview *game.ActionPreview
	err     error
}

type acidArrowConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

const acidArrowUsage = "On the isolated Wizard's encounter turn, use /acid-arrow to preview; then /confirm-acid-arrow or /cancel-acid-arrow."

// updateAcidArrow handles the Acid Arrow commands and their results. It
// reports whether the message belonged to them.
func (a *App) updateAcidArrow(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case acidArrowPreparedMsg:
		a.turnBusy = false
		if msg.err != nil || msg.preview == nil {
			a.systemSay("Acid Arrow is unavailable for this campaign.")
			return nil, true
		}
		// The encounter offers its one foe as the only target.
		if !msg.preview.Available || len(msg.preview.Targets) != 1 {
			// The reason can end with an /as command to copy.
			a.systemSay(msg.preview.Reason + "\n" + acidArrowUsage)
			return nil, true
		}
		target := msg.preview.Targets[0]
		a.acidArrowRequest = &engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: msg.preview.ExpectedRevision, Intent: msg.preview.Intent, TargetID: target.ID}
		a.systemSay("Preview only: " + strings.Join(msg.preview.Options, " ") + " Target: " + target.Label + ". /confirm-acid-arrow to cast; /cancel-acid-arrow to dismiss.")
		return nil, true
	case acidArrowConfirmedMsg:
		a.turnBusy = false
		text := "Delivery uncertain; /confirm-acid-arrow retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.acidArrowRequest = nil
			text = "Action changed; prepare Acid Arrow again."
		}
		if msg.err == nil && msg.result != nil {
			a.acidArrowRequest = nil
			text = msg.result.Narrative
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(msg.Input)
		if len(fields) == 0 || !slices.Contains([]string{"/acid-arrow", "/confirm-acid-arrow", "/cancel-acid-arrow"}, fields[0]) {
			return nil, false
		}
		return a.submitAcidArrow(fields), true
	}
	return nil, false
}

func (a *App) submitAcidArrow(fields []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(acidArrowEngine)
	if !ok {
		return nil
	}
	if len(fields) != 1 {
		a.systemSay(acidArrowUsage)
		return nil
	}
	ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
	switch fields[0] {
	case "/cancel-acid-arrow":
		a.acidArrowRequest = nil
		a.systemSay("Acid Arrow dismissed; nothing was rolled or spent.")
		return nil
	case "/confirm-acid-arrow":
		if a.acidArrowRequest == nil {
			a.systemSay(acidArrowUsage)
			return nil
		}
		request := *a.acidArrowRequest
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return acidArrowConfirmedMsg{result, err}
		}
	}
	if a.acidArrowRequest != nil {
		a.systemSay("Confirm/retry or cancel the pending Acid Arrow first.")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		preview, err := se.PreviewAcidArrow(ctx, campaign)
		return acidArrowPreparedMsg{preview, err}
	}
}
