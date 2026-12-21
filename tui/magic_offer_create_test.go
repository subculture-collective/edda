package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	"github.com/google/uuid"
)

type magicCreationTUI struct {
	*magicWithdrawalTUI
	creates  []magicOfferCreation
	behavior string
}

func (m *magicCreationTUI) OpenBasicPotionOffer(_ context.Context, campaign, owner, actor uuid.UUID, facts game.OfferFacts) (uuid.UUID, error) {
	m.creates = append(m.creates, magicOfferCreation{campaign: campaign, owner: owner, actor: actor, facts: facts})
	if campaign != m.campaign || owner != m.owner || actor != m.second || facts.LocationID != m.to ||
		facts.Identity != srd521.HealingPotionIdentity || facts.Base != "" {
		return uuid.Nil, engine.ErrRulingNotFound
	}
	switch m.behavior {
	case "lost":
		m.current = m.replacement
		return uuid.Nil, errors.New("private price and diagnostic")
	case "duplicate":
		m.current = m.offer
		return uuid.Nil, engine.ErrActionRefresh
	default:
		m.current = m.offer
		return m.offer, nil
	}
}

func TestTUIMagicOfferCreationRequiresExactFreshReview(t *testing.T) {
	f := &magicOfferTUI{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, campaign: uuid.New(), second: uuid.New(), foreign: uuid.New(), offer: uuid.New()}
	m := &magicCreationTUI{magicWithdrawalTUI: &magicWithdrawalTUI{magicOfferTUI: f, replacement: uuid.New()}}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.ID = dbutil.ToPgtype(m.campaign)
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	savedScene := &game.RulingScene{Actor: m.actor, Location: &m.from}
	savedCircle := &game.CircleAuthoringView{Actor: m.actor, Scene: m.from}
	savedMedicine := &gmMedicineViewMsg{}
	u.a.records.gm.scene = savedScene
	u.a.records.gm.circle = savedCircle
	u.a.records.gm.medicine = savedMedicine
	send := func(input string) {
		t.Helper()
		out, cmd := u.a.Update(narrative.SubmitMsg{Input: input})
		u.a = out.(App)
		for cmd != nil {
			out, cmd = u.a.Update(cmd())
			u.a = out.(App)
		}
	}
	const command = "/as Rowan /gm potion-offer create sells "
	for _, value := range []string{"", "0", "-1", "+1", "1.2", "1e4", "1000000000001", "99999999999999999999"} {
		send(command + value)
	}
	send("/gm potion-offer create sells 50")
	if m.sceneReads != 0 || len(m.creates) != 0 || u.a.records.gm.magicOfferCreation != nil {
		t.Fatal("malformed or default actor reached review")
	}
	send("/as Foreign /gm potion-offer create sells 50")
	if m.offerReads != 0 || u.a.records.gm.magicOfferCreation != nil {
		t.Fatal("foreign author reached exact read")
	}
	m.current = m.offer
	send(command + "4321")
	if u.a.records.gm.magicOfferCreation != nil || len(m.creates) != 0 {
		t.Fatal("active offer accepted review")
	}
	m.current = uuid.Nil

	send(command + "4321")
	draft := u.a.records.gm.magicOfferCreation
	exact := magicOfferCreation{campaign: m.campaign, owner: m.owner, actor: m.second,
		facts: game.OfferFacts{LocationID: m.to, Identity: srd521.HealingPotionIdentity, Direction: srd521.OfferSells, PriceCP: 4321}}
	if draft == nil || *draft != exact || len(m.creates) != 0 {
		t.Fatalf("inexact or writing review: %+v", draft)
	}
	u.shows("4321 CP")
	send("/as Mira /confirm-gm")
	cmd, handled := u.a.submitPendingMagicCreation(engine.WithActor(u.a.ctx, m.actor), []string{"/confirm-gm"})
	if !handled || cmd != nil || u.a.records.gm.magicOfferCreation != draft || len(m.creates) != 0 {
		t.Fatal("different actor consumed review")
	}
	send("/as Rowan /gm potion-offer withdraw sells " + m.offer.String())
	if u.a.records.gm.magicOfferWithdrawal != nil {
		t.Fatal("withdrawal overwrote creation")
	}
	send("/cancel-gm")
	send("/confirm-gm")
	if u.a.records.gm.magicOfferCreation != nil || len(m.creates) != 0 {
		t.Fatal("cancel wrote")
	}

	send(command + "4321")
	m.current = m.offer
	send("/confirm-gm")
	u.shows("Creation was not sent")
	if len(m.creates) != 0 || u.a.records.gm.magicOfferCreation != nil {
		t.Fatal("fresh check ignored existing record")
	}
	m.current = uuid.Nil
	send(command + "4321")
	m.moved = true
	send("/confirm-gm")
	if len(m.creates) != 0 || m.lastScene != m.to {
		t.Fatal("used different scene or wrote after stale check")
	}
	m.moved = false

	for _, mode := range []string{"lost", "duplicate"} {
		m.current, m.behavior = uuid.Nil, mode
		send(command + "4321")
		send("/confirm-gm")
		u.shows("Creation was not confirmed")
		u.shows(m.current.String())
		send("/confirm-gm")
	}
	if len(m.creates) != 2 || m.creates[0] != exact || m.creates[1] != exact ||
		strings.Contains(u.a.narrativeView().View(), "Creation confirmed") ||
		strings.Contains(u.a.narrativeView().View(), "private price and diagnostic") {
		t.Fatal("loss or duplicate retried, leaked or inferred creation")
	}
	m.current, m.behavior = uuid.Nil, ""
	send("/as Rowan /gm potion-offer create buys 1000000000000")
	send("/confirm-gm")
	u.shows("Creation confirmed. Offer ID: " + m.offer.String())
	if len(m.creates) != 3 || m.creates[2].facts.PriceCP != srd521.MaxCoinPriceCP ||
		m.creates[2].facts.Direction != srd521.OfferBuys || m.creates[2].actor != m.second || m.creates[2].facts.LocationID != m.to {
		t.Fatalf("acknowledged intent was not exact: %+v", m.creates)
	}
	if u.a.records.gm.scene != savedScene || u.a.records.gm.circle != savedCircle || u.a.records.gm.medicine != savedMedicine ||
		u.a.records.gm.pending != nil || u.a.records.gm.magicOfferWithdrawal != nil || len(m.writes) != 0 {
		t.Fatal("creation disturbed unrelated trusted state")
	}
}
