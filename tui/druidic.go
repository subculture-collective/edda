package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type druidicTUI interface {
	CurrentDruidicActor(context.Context, uuid.UUID) (uuid.UUID, error)
	PreviewDruidic(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (engine.DruidicPreview, error)
	ConfirmDruidic(context.Context, uuid.UUID, uuid.UUID, engine.DruidicRequest) (engine.DruidicReceipt, error)
}
type druidicPrepared struct {
	pre     engine.DruidicPreview
	request engine.DruidicRequest
	err     error
}
type druidicConfirmed struct {
	receipt engine.DruidicReceipt
	err     error
}

func (a *App) updateDruidic(msg tea.Msg) (tea.Cmd, bool) {
	g := &a.records.gm
	switch m := msg.(type) {
	case druidicPrepared:
		a.turnBusy = false
		if m.err != nil {
			a.systemSay("Druidic is unavailable here.")
			return nil, true
		}
		if m.pre.Known {
			for _, text := range m.pre.Text {
				a.systemSay("Druidic: " + text)
			}
		}
		if m.request.Kind == "" {
			if len(m.pre.Text) == 0 {
				a.systemSay("No Druidic writing is visible to you. Use /druidic search or /druidic write MESSAGE.")
			}
			return nil, true
		}
		if m.request.Kind == "write" && !m.pre.Known {
			a.systemSay("You don't know Druidic.")
			return nil, true
		}
		g.druidic = &m.request
		a.systemSay("Use /confirm-druidic or /cancel-druidic.")
		return nil, true
	case druidicConfirmed:
		a.turnBusy = false
		switch {
		case errors.Is(m.err, engine.ErrActionRefresh), errors.Is(m.err, engine.ErrActionIDConflict):
			g.druidic = nil
			a.systemSay("Druidic action changed or unavailable; prepare it again.")
		case m.err != nil:
			a.systemSay("Delivery uncertain; /confirm-druidic retries the same action.")
		default:
			g.druidic = nil
			if m.receipt.Written {
				a.systemSay("Druidic message left.")
			} else if m.receipt.Presence {
				a.systemSay("You spot Druidic writing.")
				for _, text := range m.receipt.Text {
					a.systemSay("Druidic: " + text)
				}
			} else {
				a.systemSay("You don't spot Druidic writing.")
			}
			if m.receipt.Check != nil {
				a.systemSay(strings.TrimSpace(fmt.Sprintf("Intelligence (Investigation): %d. %s", m.receipt.Check.Total, m.receipt.Check.Luck.Note())))
			}
		}
		return nil, true
	case narrative.SubmitMsg:
		cmd, tail, _ := strings.Cut(strings.TrimSpace(m.Input), " ")
		if cmd != "/druidic" && cmd != "/confirm-druidic" && cmd != "/cancel-druidic" {
			return nil, false
		}
		if a.turnBusy {
			return nil, true
		}
		svc, ok := a.engine.(druidicTUI)
		if !ok || g.owner == uuid.Nil || g.owner != dbutil.FromPgtype(a.campaign.CreatedBy) {
			a.systemSay("Druidic is unavailable.")
			return nil, true
		}
		campaign := dbutil.FromPgtype(a.campaign.ID)
		ctx, owner := a.ctx, g.owner
		if cmd == "/cancel-druidic" {
			g.druidic = nil
			a.systemSay("Druidic action canceled.")
			return nil, true
		}
		if cmd == "/confirm-druidic" {
			if g.druidic == nil {
				a.systemSay("Prepare a Druidic action first.")
				return nil, true
			}
			req := *g.druidic
			a.turnBusy = true
			return func() tea.Msg {
				r, err := svc.ConfirmDruidic(ctx, campaign, owner, req)
				return druidicConfirmed{r, err}
			}, true
		}
		if g.druidic != nil {
			a.systemSay("Confirm or cancel the prepared Druidic action first.")
			return nil, true
		}
		kind, text, _ := strings.Cut(tail, " ")
		if !(kind == "" || (kind == "search" && text == "") || (kind == "write" && strings.TrimSpace(text) != "")) {
			a.systemSay("Use /druidic, /druidic search, or /druidic write MESSAGE.")
			return nil, true
		}
		a.turnBusy = true
		return func() tea.Msg {
			actor, err := svc.CurrentDruidicActor(ctx, campaign)
			if err != nil {
				return druidicPrepared{err: err}
			}
			pre, err := svc.PreviewDruidic(ctx, campaign, owner, actor)
			return druidicPrepared{pre, engine.DruidicRequest{Actor: actor, ID: uuid.New(), Revision: pre.Revision, Kind: kind, Text: text}, err}
		}, true
	}
	return nil, false
}
