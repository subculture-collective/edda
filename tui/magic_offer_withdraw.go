package tui

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const magicOfferWithdrawHelp = "/as NAME /gm potion-offer withdraw sells|buys OFFER-ID (review one exact withdrawal)"

type magicOfferWithdrawer interface {
	magicOfferReader
	WithdrawBasicMagicOffer(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, string, string) error
}

type magicOfferWithdrawal struct {
	campaign, owner, actor, scene, offer uuid.UUID
	direction                            string
}

type gmMagicOfferReviewMsg struct {
	exact     magicOfferWithdrawal
	actorName string
	ok        bool
}

type gmMagicOfferWithdrawnMsg struct {
	read               gmMagicOfferMsg
	acknowledged, sent bool
}

func (a *App) reviewMagicOfferWithdrawal(ctx context.Context, campaign, owner, actor uuid.UUID, gm gmEngine, args []string) tea.Cmd {
	if actor == uuid.Nil || len(args) != 2 || (args[0] != srd521.OfferSells && args[0] != srd521.OfferBuys) {
		a.systemSay(magicOfferWithdrawHelp)
		return nil
	}
	offer, err := uuid.Parse(args[1])
	if err != nil || offer == uuid.Nil || args[1] != offer.String() {
		a.systemSay(magicOfferWithdrawHelp)
		return nil
	}
	service, ok := a.engine.(magicOfferWithdrawer)
	if !ok {
		a.systemSay("Potion offer withdrawal unavailable.")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		exact := magicOfferWithdrawal{campaign: campaign, owner: owner, actor: actor, offer: offer, direction: args[0]}
		msg := gmMagicOfferReviewMsg{exact: exact}
		scene, err := gm.RulingScene(ctx, campaign, owner, actor)
		if err != nil || scene == nil || scene.Actor != actor || scene.Location == nil || *scene.Location == uuid.Nil {
			return msg
		}
		msg.exact.scene = *scene.Location
		msg.actorName = scene.Name
		if msg.actorName == "" {
			msg.actorName = actor.String()
		}
		id, err := service.ReadMagicOffer(ctx, campaign, owner, actor, *scene.Location, exact.direction, srd521.HealingPotionIdentity)
		msg.ok = err == nil && id != nil && *id == offer
		return msg
	}
}

func (a *App) magicOfferScope(campaign, owner uuid.UUID) bool {
	return owner != uuid.Nil && campaign != uuid.Nil &&
		campaign == dbutil.FromPgtype(a.campaign.ID) && owner == a.records.gm.owner && owner == dbutil.FromPgtype(a.campaign.CreatedBy)
}

func (a *App) showMagicOfferReview(m gmMagicOfferReviewMsg) {
	if !a.magicOfferScope(m.exact.campaign, m.exact.owner) {
		return
	}
	a.turnBusy = false
	if !m.ok {
		a.systemSay("That exact Potion offer is not available to withdraw. Check the chosen character's current offer again.")
		return
	}
	g := &a.records.gm
	if g.pending != nil || g.magicOfferWithdrawal != nil || g.magicOfferCreation != nil {
		a.systemSay("Use /confirm-gm or /cancel-gm for the pending ruling first.")
		return
	}
	g.magicOfferWithdrawal = &m.exact
	a.systemSay(fmt.Sprintf("Review for %s: withdraw the basic Potion of Healing offer where the vendor %s. Offer ID: %s. Nothing has changed. /confirm-gm or /cancel-gm.", m.actorName, m.exact.direction, m.exact.offer))
}

// An offer uses separately typed pending state so its confirmation and
// cancellation never clear a different actor's cached rulings or draft.
func (a *App) submitPendingMagicOffer(ctx context.Context, fields []string) (tea.Cmd, bool) {
	g := &a.records.gm
	draft := g.magicOfferWithdrawal
	if draft == nil {
		return nil, false
	}
	if !a.magicOfferScope(draft.campaign, draft.owner) {
		g.magicOfferWithdrawal = nil
		a.systemSay("The Potion offer selection is no longer current. Check it and review again.")
		return nil, true
	}

	if len(fields) == 1 && fields[0] == "/cancel-gm" {
		g.magicOfferWithdrawal = nil
		a.systemSay("Potion offer withdrawal dismissed. Nothing changed.")
		return nil, true
	}
	if len(fields) != 1 || fields[0] != "/confirm-gm" {
		a.systemSay("Use /confirm-gm or /cancel-gm for the pending Potion offer withdrawal first.")
		return nil, true
	}
	if actor, named := engine.ActorFromContext(ctx); named && actor != draft.actor {
		a.systemSay("That Potion offer belongs to the previewed character. Confirm without switching characters, or cancel it.")
		return nil, true
	}
	service, ok := a.engine.(magicOfferWithdrawer)
	g.magicOfferWithdrawal = nil
	if !ok {
		a.systemSay("Potion offer withdrawal unavailable.")
		return nil, true
	}
	exact := *draft
	a.turnBusy = true
	return func() tea.Msg {
		read := gmMagicOfferMsg{campaign: exact.campaign, owner: exact.owner}
		read.id, read.err = service.ReadMagicOffer(ctx, exact.campaign, exact.owner, exact.actor, exact.scene, exact.direction, srd521.HealingPotionIdentity)
		if read.err != nil || read.id == nil || *read.id != exact.offer {
			return gmMagicOfferWithdrawnMsg{read: read}
		}
		err := service.WithdrawBasicMagicOffer(ctx, exact.campaign, exact.owner, exact.actor, exact.scene, exact.offer, exact.direction, srd521.HealingPotionIdentity)
		// The same exact lookup, not a new selected scene and not a retry
		// of the mutation, supplies observable state after delivery.
		read.id, read.err = service.ReadMagicOffer(ctx, exact.campaign, exact.owner, exact.actor, exact.scene, exact.direction, srd521.HealingPotionIdentity)
		return gmMagicOfferWithdrawnMsg{read: read, acknowledged: err == nil, sent: true}
	}, true
}

func (a *App) showMagicOfferWithdrawal(msg gmMagicOfferWithdrawnMsg) {
	if !a.magicOfferScope(msg.read.campaign, msg.read.owner) {
		return
	}
	switch {
	case msg.acknowledged:
		a.systemSay("Withdrawal confirmed for the reviewed Potion offer.")
	case msg.sent:
		a.systemSay("Withdrawal was not confirmed. The current offer status does not tell you what happened to that request. Review again before making any change.")
	default:
		a.systemSay("Withdrawal was not sent: the reviewed offer is no longer confirmed open. Review again before making any change.")
	}
	a.showMagicOffer(msg.read)
}
