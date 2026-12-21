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

type magicOfferTUI struct {
	rulingMock
	campaign, second, foreign, offer uuid.UUID
	moved, wrongSceneActor           bool
	sceneReads, offerReads           int
	lastActor, lastScene             uuid.UUID
	lastDirection                    string
}

func (m *magicOfferTUI) FindActor(_ context.Context, campaign uuid.UUID, name string) (engine.Actor, error) {
	if campaign != m.campaign {
		return engine.Actor{}, engine.ErrRulingNotFound
	}
	switch name {
	case "Mira":
		return engine.Actor{ID: m.actor, Name: name}, nil
	case "Rowan":
		return engine.Actor{ID: m.second, Name: name}, nil
	case "Foreign":
		return engine.Actor{ID: m.foreign, Name: name}, nil
	default:
		return engine.Actor{}, engine.ActorError{Reason: "Unknown owned character."}
	}
}
func (m *magicOfferTUI) RulingScene(_ context.Context, campaign, owner, actor uuid.UUID) (*game.RulingScene, error) {
	m.sceneReads++
	if campaign != m.campaign || owner != m.owner || actor == m.foreign || actor == uuid.Nil {
		return nil, errors.New("private foreign scene diagnostic")
	}
	location := m.from
	if actor == m.second {
		location = m.to
	}
	if m.wrongSceneActor {
		actor = m.actor
	}
	return &game.RulingScene{Actor: actor, Location: &location}, nil
}
func (m *magicOfferTUI) ReadMagicOffer(_ context.Context, campaign, owner, actor, scene uuid.UUID, direction, identity string) (*uuid.UUID, error) {
	m.offerReads++
	m.lastActor, m.lastScene, m.lastDirection = actor, scene, direction
	if m.moved || campaign != m.campaign || owner != m.owner || (actor == m.second && scene != m.to) ||
		(actor == m.actor && scene != m.from) || identity != srd521.HealingPotionIdentity {
		return nil, errors.New("private stale trade diagnostic")
	}
	if direction == srd521.OfferSells {
		return &m.offer, nil
	}
	if direction == srd521.OfferBuys {
		return nil, nil
	}
	return nil, engine.ErrRulingNotFound
}

func TestTUIMagicOfferChecksOnlyExplicitCurrentActor(t *testing.T) {
	m := &magicOfferTUI{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}, campaign: uuid.New(), second: uuid.New(), foreign: uuid.New(), offer: uuid.New()}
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
	u.a.enableRulings(uuid.New())
	send("/as Rowan /gm potion-offer sells")
	u.shows("GM controls unavailable")
	if m.sceneReads != 0 || m.offerReads != 0 {
		t.Fatal("unverified owner reached read endpoint")
	}
	u.a.enableRulings(m.owner)
	for _, s := range []string{"/gm potion-offer sells", "/as Rowan /gm potion-offer trade", "/as Rowan /gm potion-offer sells " + m.foreign.String(), "/as Rowan /gm potion-offer"} {
		send(s)
	}
	if m.sceneReads != 0 || m.offerReads != 0 {
		t.Fatal("implicit or malformed request reached read endpoint")
	}
	// A cached GM scene for Mira may exist from older commands. It cannot
	// become the scene or actor of Rowan's lookup.
	u.a.records.gm.scene = &game.RulingScene{Actor: m.actor, Location: &m.from}
	send("/as Rowan /gm potion-offer sells")
	u.shows("Offer ID: " + m.offer.String())
	if m.sceneReads != 1 || m.offerReads != 1 || m.lastActor != m.second || m.lastScene != m.to || m.lastDirection != "sells" {
		t.Fatal("cached or wrong actor selected")
	}
	send("/as Mira /gm potion-offer buys")
	u.shows("No open basic Potion of Healing offer was found")
	if m.lastActor != m.actor || m.lastScene != m.from || m.lastDirection != "buys" {
		t.Fatal("direction or current scene did not change")
	}
	m.moved = true
	send("/as Rowan /gm potion-offer sells")
	u.shows("Potion offer status unavailable")
	if m.offerReads != 3 {
		t.Fatalf("incorrect stale handling: %d", m.offerReads)
	}
	send("/as Foreign /gm potion-offer sells")
	if m.offerReads != 3 {
		t.Fatal("foreign actor reached exact offer query")
	}
	m.wrongSceneActor = true
	send("/as Rowan /gm potion-offer sells")
	if m.offerReads != 3 {
		t.Fatal("scene for wrong actor reached exact offer query")
	}
	if strings.Contains(u.a.narrativeView().View(), "private ") {
		t.Fatal("native diagnostic leaked into TUI")
	}
	// A prior pending GM mutation is preserved and must be handled before
	// reading; this command must never consume it or authorize a write.
	send("/gm door closed 5 Oak gate")
	if u.a.records.gm.pending == nil {
		t.Fatal("expected separately staged GM command")
	}
	send("/as Rowan /gm potion-offer sells")
	if m.offerReads != 3 || u.a.records.gm.pending == nil || len(m.writes) != 0 {
		t.Fatal("read crossed pending mutation")
	}
	send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("read/cancel performed a write")
	}
}
