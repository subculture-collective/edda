package tui

import (
	"context"
	"errors"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type saveDamageEngine interface {
	PreviewSaveDamage(context.Context, uuid.UUID) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

// failedSaveEngine previews a choice on a failed saving throw whose damage
// waits.
type failedSaveEngine interface {
	PreviewFailedSave(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
}

type countercharmEngine interface {
	PreviewCountercharm(context.Context, uuid.UUID) (*game.ActionPreview, error)
}

// failedSaveChoices are the words /saving-throw takes after a known failure.
var failedSaveChoices = []string{srd521.FailedSaveIndomitable, srd521.FailedSaveInspiration, srd521.FailedSaveOwnLuck, srd521.FailedSaveFate, srd521.FailedSaveRing, srd521.FailedSaveAccept}

type saveDamagePreparedMsg struct {
	preview *game.ActionPreview
	err     error
}

type saveDamageConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

const saveDamageUsage = "Use /saving-throw to preview the declared effect you save against; then /confirm-saving-throw or /cancel-saving-throw. After a failure that waits for your choice, use /saving-throw indomitable, /saving-throw bardic-inspiration, /saving-throw dark-ones-own-luck, /saving-throw boon-of-fate, /saving-throw ring-of-evasion or /saving-throw accept."

// updateSaveDamage handles the declared saving throw commands and their
// results. It reports whether the message belonged to them.
func (a *App) updateSaveDamage(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case saveDamagePreparedMsg:
		a.turnBusy = false
		a.logActionError("saving throw preview failed", msg.err)
		a.saveDamagePrepared(msg)
		return nil, true
	case saveDamageConfirmedMsg:
		a.turnBusy = false
		a.logActionError("saving throw confirmation failed", msg.err)
		text := "Delivery uncertain; /confirm-saving-throw retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.saveDamageRequest = nil
			text = "Action changed; prepare the saving throw again."
		}
		if msg.err == nil && msg.result != nil {
			a.saveDamageRequest = nil
			text = msg.result.Narrative
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(msg.Input)
		if len(fields) == 0 || !slices.Contains([]string{"/saving-throw", "/confirm-saving-throw", "/cancel-saving-throw", "/countercharm"}, fields[0]) {
			return nil, false
		}
		return a.submitSaveDamage(fields), true
	}
	return nil, false
}

// submitSaveDamage accepts no die, damage or choice: the server holds the
// declared effect.
func (a *App) submitSaveDamage(fields []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	if fields[0] == "/countercharm" {
		if len(fields) != 1 || a.saveDamageRequest != nil {
			a.systemSay("Use /countercharm to preview the declared trigger, then /confirm-saving-throw or /cancel-saving-throw.")
			return nil
		}
		ce, ok := a.engine.(countercharmEngine)
		if !ok {
			return nil
		}
		ctx, campaign := a.ctx, db.FromPgUUID(a.campaign.ID)
		a.turnBusy = true
		return func() tea.Msg {
			preview, err := ce.PreviewCountercharm(ctx, campaign)
			return saveDamagePreparedMsg{preview, err}
		}
	}
	choice := ""
	if len(fields) == 2 && fields[0] == "/saving-throw" && slices.Contains(failedSaveChoices, fields[1]) {
		choice = fields[1]
	} else if len(fields) != 1 {
		a.systemSay(saveDamageUsage)
		return nil
	}
	ctx, campaign := a.ctx, db.FromPgUUID(a.campaign.ID)
	switch fields[0] {
	case "/cancel-saving-throw":
		a.saveDamageRequest = nil
		a.systemSay("Saving throw confirmation dismissed. The effect stays declared.")
		return nil
	}
	se, ok := a.engine.(saveDamageEngine)
	if !ok {
		return nil
	}
	switch fields[0] {
	case "/confirm-saving-throw":
		if a.saveDamageRequest == nil {
			a.systemSay(saveDamageUsage)
			return nil
		}
		request := *a.saveDamageRequest
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return saveDamageConfirmedMsg{result, err}
		}
	}
	if a.saveDamageRequest != nil {
		a.systemSay("Confirm/retry or cancel the pending saving throw first.")
		return nil
	}
	if choice != "" {
		fe, ok := a.engine.(failedSaveEngine)
		if !ok {
			a.systemSay(saveDamageUsage)
			return nil
		}
		a.turnBusy = true
		return func() tea.Msg {
			preview, err := fe.PreviewFailedSave(ctx, campaign, choice)
			return saveDamagePreparedMsg{preview, err}
		}
	}
	a.turnBusy = true
	return func() tea.Msg {
		preview, err := se.PreviewSaveDamage(ctx, campaign)
		return saveDamagePreparedMsg{preview, err}
	}
}

func (a *App) saveDamagePrepared(msg saveDamagePreparedMsg) {
	if msg.err != nil || msg.preview == nil {
		a.systemSay("The saving throw is unavailable for this campaign's character.")
		return
	}
	preview := msg.preview
	if !preview.Available {
		a.systemSay(preview.Reason + " " + saveDamageUsage)
		return
	}
	a.saveDamageRequest = &engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
	a.systemSay("Preview only: " + strings.Join(preview.Options, " ") + " /confirm-saving-throw to commit; /cancel-saving-throw to dismiss.")
}
