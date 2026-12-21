package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type magicPolicyStatusTUI struct {
	magicOfferTUI
	id               *uuid.UUID
	err              error
	reads, findReads int
}

func (m *magicPolicyStatusTUI) FindActor(ctx context.Context, c uuid.UUID, name string) (engine.Actor, error) {
	m.findReads++
	return m.magicOfferTUI.FindActor(ctx, c, name)
}

func (m *magicPolicyStatusTUI) ReadMagicPolicy(ctx context.Context, c, owner uuid.UUID) (*uuid.UUID, error) {
	m.reads++
	if _, named := engine.ActorFromContext(ctx); named || c != m.campaign || owner != m.owner {
		return nil, errors.New("wrong scope")
	}
	return m.id, m.err
}

func TestTUIMagicPolicyStatusIsOwnerReadOnly(t *testing.T) {
	m := &magicPolicyStatusTUI{magicOfferTUI: magicOfferTUI{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New()}, campaign: uuid.New()}}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.ID = dbutil.ToPgtype(m.campaign)
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	send := func(s string) {
		t.Helper()
		out, cmd := u.a.Update(narrative.SubmitMsg{Input: s})
		u.a = out.(App)
		for cmd != nil {
			out, cmd = u.a.Update(cmd())
			u.a = out.(App)
		}
	}
	const lookup = "/gm magic-item-policy"
	u.a.enableRulings(uuid.New())
	send(lookup)
	u.shows("GM controls unavailable.")
	u.a.enableRulings(m.owner)
	send("/as Mira " + lookup)
	u.shows("without /as")
	send(lookup + " on")
	if m.reads != 0 || m.findReads != 0 {
		t.Fatal("invalid command reached data owner")
	}
	var confirmed bool
	u.a.records.gm.pending = func() tea.Msg { confirmed = true; return nil }
	send(lookup)
	u.shows("The campaign-wide magic item policy is off.")
	id := uuid.New()
	m.id = &id
	send(lookup)
	u.shows("The campaign-wide magic item policy is on.")
	m.err = errors.New("private engine diagnostic")
	send(lookup)
	u.shows("Magic item policy status unavailable.")
	if strings.Contains(u.a.View(), id.String()) || strings.Contains(u.a.View(), m.err.Error()) {
		t.Fatal("native policy identity or diagnostic leaked")
	}
	if m.reads != 3 || m.findReads != 0 || m.sceneReads != 0 || m.offerReads != 0 || confirmed {
		t.Fatal("extra queries or mutation on readback")
	}
	u.a.campaign.Status = "archived"
	send(lookup)
	if m.reads != 3 {
		t.Fatal("inactive campaign reached policy reader")
	}
	u.a.campaign.Status = "active"
	send("/confirm-gm")
	if !confirmed {
		t.Fatal("readback removed prior pending ruling")
	}
}
