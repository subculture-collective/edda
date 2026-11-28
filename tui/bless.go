package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type blessEngine interface {
	PreviewBless(context.Context, uuid.UUID) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

// blessPreparedMsg answers /bless; picks holds the 1-based recipient numbers,
// or none to list the offered creatures.
type blessPreparedMsg struct {
	preview *game.ActionPreview
	picks   []int
	err     error
}

type blessConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

const blessUsage = "Use /bless to list recipients, then /bless <number> [<number>] [<number>]; then /confirm-bless or /cancel-bless."

// updateBless handles the Bless commands and their results. It reports whether
// the message belonged to them.
func (a *App) updateBless(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case blessPreparedMsg:
		a.turnBusy = false
		a.blessPrepared(msg)
		return nil, true
	case blessConfirmedMsg:
		a.turnBusy = false
		text := "Delivery uncertain; /confirm-bless retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.blessRequest = nil
			text = "Action changed; prepare Bless again."
		}
		if msg.err == nil && msg.result != nil {
			a.blessRequest = nil
			text = msg.result.Narrative
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(msg.Input)
		if len(fields) == 0 || !slices.Contains([]string{"/bless", "/confirm-bless", "/cancel-bless"}, fields[0]) {
			return nil, false
		}
		return a.submitBless(fields), true
	}
	return nil, false
}

func (a *App) submitBless(fields []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(blessEngine)
	if !ok {
		return nil
	}
	ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
	command, args := fields[0], fields[1:]
	picks := make([]int, 0, len(args))
	for _, arg := range args {
		number, err := strconv.Atoi(arg)
		if err != nil || number < 1 || slices.Contains(picks, number) {
			a.systemSay(blessUsage)
			return nil
		}
		picks = append(picks, number)
	}
	if len(picks) > srd521.BlessMaxRecipients || (command != "/bless" && len(args) != 0) {
		a.systemSay(blessUsage)
		return nil
	}
	switch command {
	case "/cancel-bless":
		a.blessRequest = nil
		a.systemSay("Bless confirmation dismissed; nothing was spent.")
		return nil
	case "/confirm-bless":
		if a.blessRequest == nil {
			a.systemSay(blessUsage)
			return nil
		}
		request := *a.blessRequest
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return blessConfirmedMsg{result, err}
		}
	}
	if a.blessRequest != nil {
		a.systemSay("Confirm/retry or cancel the pending Bless first.")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		preview, err := se.PreviewBless(ctx, campaign)
		return blessPreparedMsg{preview, picks, err}
	}
}

func (a *App) blessPrepared(msg blessPreparedMsg) {
	if msg.err != nil || msg.preview == nil {
		a.systemSay("Bless is unavailable for this campaign.")
		return
	}
	preview := msg.preview
	if !preview.Available {
		a.systemSay(preview.Reason)
		return
	}
	if len(msg.picks) == 0 {
		lines := []string{"Known recipients:"}
		for i, target := range preview.Targets {
			lines = append(lines, fmt.Sprintf("%d. %s", i+1, target.Label))
		}
		a.systemSay(strings.Join(lines, "\n") + "\nNothing spent. " + blessUsage)
		return
	}
	request := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
	names := make([]string, 0, len(msg.picks))
	for _, number := range msg.picks {
		if number > len(preview.Targets) {
			a.systemSay("That recipient number is not offered; list them again with /bless.")
			return
		}
		target := preview.Targets[number-1]
		request.TargetIDs = append(request.TargetIDs, target.ID)
		names = append(names, target.Label)
	}
	a.blessRequest = &request
	a.systemSay("Preview only: " + strings.Join(preview.Options, " ") + " Recipients: " + strings.Join(names, ", ") + ". /confirm-bless to commit; /cancel-bless to dismiss.")
}
