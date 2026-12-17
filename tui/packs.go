package tui

import (
	"context"
	"errors"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type packRequest struct {
	engine.PreparedAction
	campaign uuid.UUID
}
type packEngine interface {
	PreviewPack(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}
type packPreparedMsg struct {
	campaign uuid.UUID
	p        *game.ActionPreview
	err      error
}
type packConfirmedMsg struct {
	campaign uuid.UUID
	result   *engine.TurnResult
	err      error
}

func (a *App) updatePack(msg tea.Msg) (tea.Cmd, bool) {
	switch m := msg.(type) {
	case packPreparedMsg:
		if m.campaign != dbutil.FromPgtype(a.campaign.ID) {
			return nil, true
		}
		a.turnBusy = false
		if m.err != nil || m.p == nil || !m.p.Available {
			a.systemSay("Pack unavailable. Refresh inventory.")
			return nil, true
		}
		a.records.pack = &packRequest{engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: m.p.ExpectedRevision, Intent: m.p.Intent}, m.campaign}
		a.systemSay(strings.Join(m.p.Options, " ") + " /confirm-unpack or /cancel-unpack")
	case packConfirmedMsg:
		if m.campaign != dbutil.FromPgtype(a.campaign.ID) {
			return nil, true
		}
		a.turnBusy = false
		switch {
		case errors.Is(m.err, engine.ErrActionRefresh):
			a.records.pack = nil
			a.systemSay("Inventory changed. Preview again.")
		case m.err != nil || m.result == nil:
			a.systemSay("Delivery uncertain. Retry with /confirm-unpack.")
		default:
			a.records.pack = nil
			a.systemSay(m.result.Narrative)
		}
	case narrative.SubmitMsg:
		f := strings.Fields(strings.ToLower(m.Input))
		if len(f) == 0 || (f[0] != "/unpack" && f[0] != "/confirm-unpack" && f[0] != "/cancel-unpack") {
			return nil, false
		}
		se, ok := a.engine.(packEngine)
		if !ok || a.turnBusy {
			return nil, true
		}
		ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
		if f[0] == "/cancel-unpack" && len(f) == 1 {
			a.records.pack = nil
			a.systemSay("Unpack prompt dismissed.")
			return nil, true
		}
		if p := a.records.pack; p != nil && p.campaign == campaign {
			if f[0] == "/confirm-unpack" && len(f) == 1 {
				a.turnBusy = true
				return func() tea.Msg {
					r, err := se.ConfirmAction(ctx, campaign, p.PreparedAction)
					return packConfirmedMsg{campaign, r, err}
				}, true
			}
			a.systemSay("Use /confirm-unpack or /cancel-unpack.")
			return nil, true
		}
		if f[0] == "/unpack" && len(f) == 2 {
			if id, err := uuid.Parse(f[1]); err == nil {
				a.turnBusy = true
				return func() tea.Msg { p, err := se.PreviewPack(ctx, campaign, id); return packPreparedMsg{campaign, p, err} }, true
			}
		}
		a.systemSay("Use /unpack ITEM-ID from inventory.")
	default:
		return nil, false
	}
	return nil, true
}
