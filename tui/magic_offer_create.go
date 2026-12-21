package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const magicOfferCreateHelp = "/as NAME /gm potion-offer create sells|buys PRICE-CP (review a new basic Potion offer priced in whole Copper Pieces)"

type magicOfferCreator interface {
	magicOfferReader
	OpenBasicPotionOffer(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.OfferFacts) (uuid.UUID, error)
}

type magicOfferCreation struct {
	campaign, owner, actor uuid.UUID
	facts                  game.OfferFacts
}

type gmMagicOfferCreateReviewMsg struct {
	exact     magicOfferCreation
	actorName string
	inactive  bool
}

type gmMagicOfferCreatedMsg struct {
	read         gmMagicOfferMsg
	acknowledged uuid.UUID
	sent         bool
}

func potionOfferPrice(raw string) (int64, bool) {
	if raw == "" || strings.IndexFunc(raw, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
		return 0, false
	}
	price, err := strconv.ParseInt(raw, 10, 64)
	return price, err == nil && price > 0 && price <= srd521.MaxCoinPriceCP
}

func (a *App) reviewMagicOfferCreation(ctx context.Context, campaign, owner, actor uuid.UUID, gm gmEngine, args []string) tea.Cmd {
	if actor == uuid.Nil || len(args) != 2 || (args[0] != srd521.OfferSells && args[0] != srd521.OfferBuys) {
		a.systemSay(magicOfferCreateHelp)
		return nil
	}
	price, valid := potionOfferPrice(args[1])
	if !valid {
		a.systemSay(fmt.Sprintf("Enter a whole Copper Piece price from 1 to %d. %s", srd521.MaxCoinPriceCP, magicOfferCreateHelp))
		return nil
	}
	service, ok := a.engine.(magicOfferCreator)
	if !ok {
		a.systemSay("Potion offer creation unavailable.")
		return nil
	}
	direction := args[0]
	a.turnBusy = true
	return func() tea.Msg {
		msg := gmMagicOfferCreateReviewMsg{exact: magicOfferCreation{campaign: campaign, owner: owner, actor: actor,
			facts: game.OfferFacts{Direction: direction, Identity: srd521.HealingPotionIdentity, PriceCP: price}}}
		scene, err := gm.RulingScene(ctx, campaign, owner, actor)
		if err != nil || scene == nil || scene.Actor != actor || scene.Location == nil || *scene.Location == uuid.Nil {
			return msg
		}
		msg.exact.facts.LocationID = *scene.Location
		msg.actorName = scene.Name
		if msg.actorName == "" {
			msg.actorName = actor.String()
		}
		id, err := service.ReadMagicOffer(ctx, campaign, owner, actor, *scene.Location, direction, srd521.HealingPotionIdentity)
		msg.inactive = err == nil && id == nil
		return msg
	}
}

func (a *App) showMagicOfferCreateReview(msg gmMagicOfferCreateReviewMsg) {
	if !a.magicOfferScope(msg.exact.campaign, msg.exact.owner) {
		return
	}
	a.turnBusy = false
	if !msg.inactive {
		a.systemSay("Creation is unavailable: that exact selection was not confirmed to have no open offer. Check the current offer before reviewing again.")
		return
	}
	g := &a.records.gm
	if g.pending != nil || g.magicOfferWithdrawal != nil || g.magicOfferCreation != nil {
		a.systemSay("Use /confirm-gm or /cancel-gm for the pending ruling first.")
		return
	}
	g.magicOfferCreation = &msg.exact
	direction := "sells to"
	if msg.exact.facts.Direction == srd521.OfferBuys {
		direction = "buys from"
	}
	a.systemSay(fmt.Sprintf("Review for %s: in the checked scene the vendor %s this character one basic Potion of Healing at %d CP. Nothing has changed. /confirm-gm or /cancel-gm.", msg.actorName, direction, msg.exact.facts.PriceCP))
}

func (a *App) submitPendingMagicCreation(ctx context.Context, fields []string) (tea.Cmd, bool) {
	g := &a.records.gm
	draft := g.magicOfferCreation
	if draft == nil {
		return nil, false
	}
	if !a.magicOfferScope(draft.campaign, draft.owner) {
		g.magicOfferCreation = nil
		a.systemSay("The new Potion offer selection is no longer current. Check it and review again.")
		return nil, true
	}
	if len(fields) == 1 && fields[0] == "/cancel-gm" {
		g.magicOfferCreation = nil
		a.systemSay("New Potion offer dismissed. Nothing changed.")
		return nil, true
	}
	if len(fields) != 1 || fields[0] != "/confirm-gm" {
		a.systemSay("Use /confirm-gm or /cancel-gm for the pending new Potion offer first.")
		return nil, true
	}
	if actor, named := engine.ActorFromContext(ctx); named && actor != draft.actor {
		a.systemSay("That new Potion offer belongs to the previewed character. Confirm without switching characters, or cancel it.")
		return nil, true
	}
	service, ok := a.engine.(magicOfferCreator)
	g.magicOfferCreation = nil
	if !ok {
		a.systemSay("Potion offer creation unavailable.")
		return nil, true
	}
	exact := *draft
	a.turnBusy = true
	return func() tea.Msg {
		read := gmMagicOfferMsg{campaign: exact.campaign, owner: exact.owner}
		refresh := func() {
			read.id, read.err = service.ReadMagicOffer(ctx, exact.campaign, exact.owner, exact.actor, exact.facts.LocationID, exact.facts.Direction, srd521.HealingPotionIdentity)
		}
		refresh()
		if read.err != nil || read.id != nil {
			return gmMagicOfferCreatedMsg{read: read}
		}
		id, err := service.OpenBasicPotionOffer(ctx, exact.campaign, exact.owner, exact.actor, exact.facts)
		if err != nil {
			id = uuid.Nil
		}
		// A later read may find an independent record; only the response
		// explicitly acknowledging this request can confirm creation.
		refresh()
		return gmMagicOfferCreatedMsg{read: read, acknowledged: id, sent: true}
	}, true
}

func (a *App) showMagicOfferCreated(msg gmMagicOfferCreatedMsg) {
	if !a.magicOfferScope(msg.read.campaign, msg.read.owner) {
		return
	}
	switch {
	case msg.acknowledged != uuid.Nil:
		a.systemSay("Creation confirmed. Offer ID: " + msg.acknowledged.String())
	case msg.sent:
		a.systemSay("Creation was not confirmed. The current offer status does not identify who created an offer or its price.")
	default:
		a.systemSay("Creation was not sent: the reviewed selection was not confirmed inactive. Check it and review again.")
	}
	a.showMagicOffer(msg.read)
}
