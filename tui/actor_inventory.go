package tui

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const namedInventoryUsage = "Use /as ACTOR-UUID /inventory to list that character's owned item IDs."

type ownedInventoryReader interface {
	ReadOwnedInventory(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*engine.OwnedInventory, error)
}

type actorInventoryMsg struct {
	campaign, owner, actor uuid.UUID
	inventory              *engine.OwnedInventory
}

func (a *App) namedInventoryScope(campaign, owner uuid.UUID) bool {
	return campaign != uuid.Nil && owner != uuid.Nil && campaign == dbutil.FromPgtype(a.campaign.ID) &&
		owner == a.records.gm.owner && owner == dbutil.FromPgtype(a.campaign.CreatedBy) &&
		a.campaign.Status == "active" && a.campaign.RulesVersion == "srd-5.2.1"
}

func (a *App) readNamedInventory(selector, command string) tea.Cmd {
	actor, err := uuid.Parse(selector)
	if err != nil || actor == uuid.Nil || actor.String() != selector || command != "/inventory" {
		a.systemSay(namedInventoryUsage)
		return nil
	}
	reader, ok := a.engine.(ownedInventoryReader)
	campaign, owner := dbutil.FromPgtype(a.campaign.ID), a.records.gm.owner
	if !ok || !a.namedInventoryScope(campaign, owner) {
		a.systemSay("That character's inventory is unavailable.")
		return nil
	}
	ctx := a.ctx
	a.turnBusy = true
	return func() tea.Msg {
		view, err := reader.ReadOwnedInventory(ctx, campaign, owner, actor)
		if err != nil {
			view = nil
		}
		return actorInventoryMsg{campaign, owner, actor, view}
	}
}

func (a *App) showNamedInventory(msg actorInventoryMsg) {
	if !a.namedInventoryScope(msg.campaign, msg.owner) {
		return
	}
	a.turnBusy = false
	inv := msg.inventory
	if inv == nil || inv.Campaign != msg.campaign || inv.Actor != msg.actor || msg.actor == uuid.Nil {
		a.systemSay("That character's inventory is unavailable.")
		return
	}
	lines := []string{"Owned inventory for " + msg.actor.String() + ":"}
	for _, item := range inv.Items {
		if item.ID == uuid.Nil || item.Quantity <= 0 {
			continue
		}
		name := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
			if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
				return ' '
			}
			return r
		}, item.Name)), " ")
		if name == "" {
			name = "Unnamed item"
		}
		lines = append(lines, fmt.Sprintf("%d × %s (%s)", item.Quantity, name, item.ID))
	}
	if len(lines) == 1 {
		lines = append(lines, "No owned items.")
	}
	a.systemSay(strings.Join(lines, "\n"))
}
