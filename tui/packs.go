package tui

import (
	"context"
	"errors"
	"strconv"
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
type toolEngine interface {
	PreviewTool(context.Context, uuid.UUID, uuid.UUID, int) (*game.ActionPreview, error)
}

func (r *packRequest) command() string {
	if strings.Contains(r.Intent.EntryID, ":utilize-") {
		return "utilize"
	}
	return "unpack"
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
			a.systemSay("Item unavailable. Refresh inventory.")
			return nil, true
		}
		a.records.pack = &packRequest{engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: m.p.ExpectedRevision, Intent: m.p.Intent}, m.campaign}
		cmd := a.records.pack.command()
		a.systemSay(strings.Join(m.p.Options, " ") + " /confirm-" + cmd + " or /cancel-" + cmd)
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
			if p := a.records.pack; p != nil {
				a.systemSay("Delivery uncertain. Retry with /confirm-" + p.command())
			}
		default:
			a.records.pack = nil
			a.systemSay(m.result.Narrative)
		}
	case narrative.SubmitMsg:
		f := strings.Fields(strings.ToLower(m.Input))
		if len(f) == 0 {
			return nil, false
		}
		switch f[0] {
		case "/unpack", "/confirm-unpack", "/cancel-unpack", "/utilize", "/confirm-utilize", "/cancel-utilize":
		default:
			return nil, false
		}
		se, ok := a.engine.(packEngine)
		if !ok || a.turnBusy {
			return nil, true
		}
		ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
		if p := a.records.pack; p != nil && p.campaign == campaign {
			cmd := p.command()
			if f[0] == "/cancel-"+cmd && len(f) == 1 {
				a.records.pack = nil
				a.systemSay("Item prompt dismissed.")
				return nil, true
			}
			if f[0] == "/confirm-"+cmd && len(f) == 1 {
				a.turnBusy = true
				return func() tea.Msg {
					r, err := se.ConfirmAction(ctx, campaign, p.PreparedAction)
					return packConfirmedMsg{campaign, r, err}
				}, true
			}
			a.systemSay("Use /confirm-" + cmd + " or /cancel-" + cmd + ".")
			return nil, true
		}
		if f[0] == "/utilize" && len(f) == 3 {
			id, err := uuid.Parse(f[1])
			index, e := strconv.Atoi(f[2])
			tools, ok := a.engine.(toolEngine)
			if ok && err == nil && e == nil && index > 0 && strconv.Itoa(index) == f[2] {
				a.turnBusy = true
				return func() tea.Msg {
					p, err := tools.PreviewTool(ctx, campaign, id, index)
					return packPreparedMsg{campaign, p, err}
				}, true
			}
		}
		if f[0] == "/unpack" && len(f) == 2 {
			if id, err := uuid.Parse(f[1]); err == nil {
				a.turnBusy = true
				return func() tea.Msg { p, err := se.PreviewPack(ctx, campaign, id); return packPreparedMsg{campaign, p, err} }, true
			}
		}
		a.systemSay("Use /unpack ITEM-ID or /utilize ITEM-ID TASK-NUMBER from inventory.")
	default:
		return nil, false
	}
	return nil, true
}
