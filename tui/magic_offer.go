package tui

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const magicOfferHelp = "/as NAME /gm potion-offer sells|buys (check the basic Potion of Healing offer)"

type magicOfferReader interface {
	ReadMagicOffer(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, string, string) (*uuid.UUID, error)
}

type gmMagicOfferMsg struct {
	campaign, owner uuid.UUID
	id              *uuid.UUID
	err             error
}

func (a *App) gmMagicOffer(ctx context.Context, campaign, owner uuid.UUID, gm gmEngine, args []string) tea.Cmd {
	actor, named := engine.ActorFromContext(ctx)
	if named && actor != uuid.Nil && len(args) > 0 && args[0] == "create" {
		return a.reviewMagicOfferCreation(ctx, campaign, owner, actor, gm, args[1:])
	}
	if named && actor != uuid.Nil && len(args) > 0 && args[0] == "withdraw" {
		return a.reviewMagicOfferWithdrawal(ctx, campaign, owner, actor, gm, args[1:])
	}
	if !named || actor == uuid.Nil || len(args) != 1 ||
		(args[0] != srd521.OfferSells && args[0] != srd521.OfferBuys) {
		a.systemSay("Choose one character explicitly. " + magicOfferHelp)
		return nil
	}
	service, ok := a.engine.(magicOfferReader)
	if !ok {
		a.systemSay("Potion offer status unavailable.")
		return nil
	}
	direction := args[0]
	a.turnBusy = true
	return func() tea.Msg {
		// Refresh the explicitly chosen actor's scene, not the cached GM
		// preview of a possibly different actor. ReadMagicOffer independently
		// revalidates owner, actor and scene, including movement between reads.
		scene, err := gm.RulingScene(ctx, campaign, owner, actor)
		if err != nil || scene == nil || scene.Actor != actor || scene.Location == nil || *scene.Location == uuid.Nil {
			return gmMagicOfferMsg{campaign: campaign, owner: owner, err: engine.ErrRulingNotFound}
		}
		id, err := service.ReadMagicOffer(ctx, campaign, owner, actor, *scene.Location, direction, srd521.HealingPotionIdentity)
		return gmMagicOfferMsg{campaign: campaign, owner: owner, id: id, err: err}
	}
}

func (a *App) showMagicOffer(m gmMagicOfferMsg) {
	if m.campaign != dbutil.FromPgtype(a.campaign.ID) || m.owner != a.records.gm.owner ||
		m.owner != dbutil.FromPgtype(a.campaign.CreatedBy) {
		return
	}
	a.turnBusy = false
	switch {
	case m.err != nil || m.id != nil && *m.id == uuid.Nil:
		a.systemSay("Potion offer status unavailable. Refresh the selected character and check again.")
	case m.id == nil:
		a.systemSay("No open basic Potion of Healing offer was found for that selection.")
	default:
		a.systemSay("An open basic Potion of Healing offer was found for that selection. Offer ID: " + m.id.String())
	}
}
