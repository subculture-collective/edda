package tui

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const magicPolicyStatusHelp = "/gm magic-item-policy (check the campaign-wide magic item policy without /as)"

type magicPolicyReader interface {
	ReadMagicPolicy(context.Context, uuid.UUID, uuid.UUID) (*uuid.UUID, error)
}

type gmMagicPolicyStatusMsg struct {
	campaign, owner uuid.UUID
	available, on   bool
}

func (a *App) readMagicPolicyStatus(ctx context.Context, campaign, owner uuid.UUID, args []string) tea.Cmd {
	if _, named := engine.ActorFromContext(ctx); named || len(args) != 0 {
		a.systemSay(magicPolicyStatusHelp)
		return nil
	}
	reader, ok := a.engine.(magicPolicyReader)
	if !ok || campaign == uuid.Nil || a.campaign.Status != "active" || a.campaign.RulesVersion != "srd-5.2.1" {
		a.systemSay("Magic item policy status unavailable.")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		id, err := reader.ReadMagicPolicy(ctx, campaign, owner)
		return gmMagicPolicyStatusMsg{campaign: campaign, owner: owner, available: err == nil && (id == nil || *id != uuid.Nil), on: id != nil}
	}
}

func (a *App) showMagicPolicyStatus(m gmMagicPolicyStatusMsg) {
	if m.campaign != dbutil.FromPgtype(a.campaign.ID) || m.owner != a.records.gm.owner ||
		m.owner != dbutil.FromPgtype(a.campaign.CreatedBy) {
		return
	}
	a.turnBusy = false
	switch {
	case a.campaign.Status != "active" || a.campaign.RulesVersion != "srd-5.2.1" || !m.available:
		a.systemSay("Magic item policy status unavailable.")
	case m.on:
		a.systemSay("The campaign-wide magic item policy is on.")
	default:
		a.systemSay("The campaign-wide magic item policy is off.")
	}
}
