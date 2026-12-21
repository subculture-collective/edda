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

type magicWithdrawalTUI struct {
	*magicOfferTUI
	current, replacement uuid.UUID
	mode                 string
	writes               []magicOfferWithdrawal
}

func (m *magicWithdrawalTUI) ReadMagicOffer(ctx context.Context, campaign, owner, actor, scene uuid.UUID, direction, identity string) (*uuid.UUID, error) {
	_, err := m.magicOfferTUI.ReadMagicOffer(ctx, campaign, owner, actor, scene, direction, identity)
	if err != nil || m.current == uuid.Nil {
		return nil, err
	}
	id := m.current
	return &id, nil
}

func (m *magicWithdrawalTUI) WithdrawBasicMagicOffer(_ context.Context, campaign, owner, actor, scene, offer uuid.UUID, direction, identity string) error {
	m.writes = append(m.writes, magicOfferWithdrawal{campaign: campaign, owner: owner, actor: actor, scene: scene, offer: offer, direction: direction})
	if campaign != m.campaign || owner != m.owner || actor != m.second || scene != m.to || identity != srd521.HealingPotionIdentity || offer != m.current {
		return engine.ErrRulingNotFound
	}
	switch m.mode {
	case "lost":
		m.current = uuid.Nil
		return errors.New("private transport delivery loss")
	case "replaced":
		m.current = m.replacement
		return engine.ErrRulingNotFound
	case "moved":
		m.moved = true
		return engine.ErrRulingNotFound
	default:
		m.current = uuid.Nil
		return nil
	}
}

func TestTUIMagicOfferWithdrawalKeepsExactReview(t *testing.T) {
	f := &magicOfferTUI{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, campaign: uuid.New(), second: uuid.New(), foreign: uuid.New(), offer: uuid.New()}
	m := &magicWithdrawalTUI{magicOfferTUI: f, current: f.offer, replacement: uuid.New()}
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
	const command = "/as Rowan /gm potion-offer withdraw buys "
	checkUnrelated := func() {
		t.Helper()
		if u.a.records.gm.scene != savedScene || u.a.records.gm.circle != savedCircle || u.a.records.gm.medicine != savedMedicine || u.a.records.gm.pending != nil || len(m.rulingMock.writes) != 0 {
			t.Fatal("withdrawal altered unrelated GM state")
		}
	}
	send("/gm potion-offer withdraw buys " + m.offer.String())
	send(command + uuid.NewString())
	send("/as Foreign /gm potion-offer withdraw buys " + m.offer.String())
	if u.a.records.gm.magicOfferWithdrawal != nil || len(m.writes) != 0 {
		t.Fatal("malformed or foreign selected an offer")
	}
	send(command + m.offer.String())
	u.shows(m.offer.String())
	d := u.a.records.gm.magicOfferWithdrawal
	want := magicOfferWithdrawal{campaign: m.campaign, owner: m.owner, actor: m.second, scene: m.to, offer: m.offer, direction: "buys"}
	if d == nil || *d != want || len(m.writes) != 0 {
		t.Fatalf("inexact or writing review: %+v", d)
	}
	send("/as Mira /confirm-gm")
	u.shows("Confirm and cancel commands keep the previewed")
	// The public /as parser rejects confirms. Also exercise the dispatch
	// defense should another caller already supply a named context.
	cmd, handled := u.a.submitPendingMagicOffer(engine.WithActor(u.a.ctx, m.actor), []string{"/confirm-gm"})
	if !handled || cmd != nil {
		t.Fatal("wrong scoped confirmation proceeded")
	}
	u.shows("belongs to the previewed character")
	if u.a.records.gm.magicOfferWithdrawal != d || len(m.writes) != 0 {
		t.Fatal("another actor consumed the pending offer")
	}
	send("/gm door closed 5 Oak gate")
	if u.a.records.gm.pending != nil {
		t.Fatal("unrelated GM action overwrote withdrawal")
	}
	send("/cancel-gm")
	send("/confirm-gm")
	checkUnrelated()
	if len(m.writes) != 0 || u.a.records.gm.magicOfferWithdrawal != nil {
		t.Fatal("cancel did not discard inertly")
	}

	send(command + m.offer.String())
	m.current = m.replacement
	send("/confirm-gm")
	u.shows("Withdrawal was not sent")
	u.shows(m.replacement.String())
	if len(m.writes) != 0 || u.a.records.gm.magicOfferWithdrawal != nil {
		t.Fatal("stale preflight sent deletion or adopted new match")
	}

	m.current, m.mode = m.offer, "lost"
	send(command + m.offer.String())
	send("/confirm-gm")
	u.shows("Withdrawal was not confirmed")
	u.shows("No open basic Potion of Healing offer was found")
	if strings.Contains(u.a.narrativeView().View(), "Withdrawal confirmed for") {
		t.Fatal("absence inferred success")
	}
	send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != want {
		t.Fatalf("loss mutated more than once or inexactly: %+v", m.writes)
	}
	checkUnrelated()

	m.current, m.mode = m.offer, "replaced"
	send(command + m.offer.String())
	send("/confirm-gm")
	if len(m.writes) != 2 || m.current != m.replacement || u.a.records.gm.magicOfferWithdrawal != nil {
		t.Fatal("replacement automatically closed or reviewed")
	}
	u.shows(m.replacement.String())
	m.mode = ""
	send(command + m.replacement.String())
	send("/confirm-gm")
	u.shows("Withdrawal confirmed for the reviewed Potion offer")
	if len(m.writes) != 3 || m.writes[2].offer != m.replacement || m.current != uuid.Nil {
		t.Fatal("confirmed exact replacement did not close")
	}

	m.current, m.mode = m.offer, "moved"
	send(command + m.offer.String())
	send("/confirm-gm")
	u.shows("Potion offer status unavailable")
	if len(m.writes) != 4 || m.lastScene != m.to || u.a.records.gm.magicOfferWithdrawal != nil {
		t.Fatal("after movement either selected a new scene or reused the old mutation")
	}
	checkUnrelated()
}
