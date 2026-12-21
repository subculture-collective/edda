package tui

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type inkTUIFixture struct {
	magicOfferTUI
	rows                                  []game.CraftRuling
	writes                                []engine.CraftRulingDeclaration
	statusReads                           int
	lost, inactive, reportDifferentRuling bool
}

func (m *inkTUIFixture) RulingScene(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.RulingScene, error) {
	scene, err := m.magicOfferTUI.RulingScene(ctx, campaign, owner, actor)
	if err != nil {
		return nil, err
	}
	if m.inactive {
		return nil, errors.New("hidden inactive actor")
	}
	// No scene ID is needed for the campaign's exact actor+product ruling.
	scene.Location = nil
	scene.Name = "Matching actor"
	if actor == m.second {
		scene.Name = "Rowan"
	}
	return scene, nil
}

func (m *inkTUIFixture) CraftRulings(_ context.Context, campaign, owner uuid.UUID) ([]game.CraftRuling, error) {
	m.statusReads++
	if campaign != m.campaign || owner != m.owner {
		return nil, errors.New("hidden unauthorized ruling status")
	}
	return m.rows, nil
}

func (m *inkTUIFixture) row(actor uuid.UUID, value string) game.CraftRuling {
	return game.CraftRuling{ID: uuid.New(), CharacterID: actor, Product: srd521.InkIdentity,
		Procedure: srd521.ProcedureNonmagicalCrafting, Kind: srd521.RulingMaterialAvailability,
		Status: "open", Value: json.RawMessage(value), GMUserID: m.owner}
}

func (m *inkTUIFixture) RecordCraftRuling(_ context.Context, campaign, owner uuid.UUID, d engine.CraftRulingDeclaration) (*game.CraftRuling, error) {
	m.writes = append(m.writes, d)
	if campaign != m.campaign || owner != m.owner {
		return nil, errors.New("hidden unauthorized ruling write")
	}
	row := m.row(d.ActorID, string(d.Value))
	m.rows = append(m.rows, row)
	if m.lost {
		return nil, errors.New("hidden lost response")
	}
	if m.reportDifferentRuling {
		row.CharacterID = m.actor
	}
	return &row, nil
}

func startInkTUI(t *testing.T) (*inkTUIFixture, func(string), func(string), func(string) bool, func() *App) {
	t.Helper()
	m := &inkTUIFixture{magicOfferTUI: magicOfferTUI{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()},
		campaign: uuid.New(), second: uuid.New(), foreign: uuid.New()}}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.ID = dbutil.ToPgtype(m.campaign)
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	send := func(input string) {
		t.Helper()
		if input == "authenticate" {
			u.a.enableRulings(m.owner)
			return
		}
		out, cmd := u.a.Update(narrative.SubmitMsg{Input: input})
		u.a = out.(App)
		for cmd != nil {
			out, cmd = u.a.Update(cmd())
			u.a = out.(App)
		}
	}
	shows := func(text string) { t.Helper(); u.shows(text) }
	has := func(text string) bool { return strings.Contains(u.a.narrativeView().View(), text) }
	return m, send, shows, has, func() *App { return &u.a }
}

func TestTUIInkMaterialOnlyExactExplicitOwnerAndActor(t *testing.T) {
	m, send, shows, has, _ := startInkTUI(t)
	send("/as Rowan /gm ink-material status")
	shows("GM controls unavailable")
	if m.statusReads != 0 || m.sceneReads != 0 {
		t.Fatal("unsigned owner reached private engine")
	}
	send("authenticate")
	for _, cmd := range []string{"/gm ink-material review", "/as Rowan /gm ink-material ink", "/as Rowan /gm ink-material status extra", "/as Foreign /gm ink-material review"} {
		send(cmd)
	}
	if m.statusReads != 0 {
		t.Fatal("implicit, extra or foreign actor reached private ruling read")
	}
	m.wrongSceneActor = true
	send("/as Rowan /gm ink-material status")
	shows("Private Ink material status unavailable")
	if m.statusReads != 0 {
		t.Fatal("different actor reached private ruling reader")
	}
	m.wrongSceneActor = false

	foreign := m.row(m.actor, "true")
	used := m.row(m.second, "true")
	used.Status = "used"
	other := m.row(m.second, "true")
	other.Product = srd521.LongbowIdentity
	m.rows = []game.CraftRuling{foreign, used, other}
	send("/as Rowan /gm ink-material status")
	shows("No open Ink material ruling")
	if m.statusReads != 1 || len(m.writes) != 0 || has(foreign.ID.String()) || has(used.ID.String()) {
		t.Fatal("status disclosed a private row or performed mutation")
	}
	send("/as Rowan /gm ink-material review")
	shows("Review for Rowan")
	shows("does not confirm tool ownership")
	send("/cancel-gm")
	shows("Ink material ruling dismissed")
	if len(m.writes) != 0 {
		t.Fatal("cancel performed a write")
	}

	send("/as Rowan /gm ink-material review")
	before := m.statusReads
	send("/as Mira /gm ink-material review")
	send("/as Mira /confirm-gm")
	if m.statusReads != before || len(m.writes) != 0 {
		t.Fatal("confirmation or review switched actors")
	}
	send("/confirm-gm")
	shows("Private Ink material ruling recorded")
	send("/confirm-gm")
	if len(m.writes) != 1 {
		t.Fatalf("unexpected number of writes: %d", len(m.writes))
	}
	d := m.writes[0]
	if d.ActorID != m.second || d.Product != srd521.InkIdentity || d.Kind != srd521.RulingMaterialAvailability ||
		string(d.Value) != "true" || d.Disclosed || d.Roll || d.ActionID != uuid.Nil {
		t.Fatalf("unexpected exact declaration: %+v", d)
	}
	if has(m.rows[len(m.rows)-1].ID.String()) || has("hidden ") {
		t.Fatal("a raw receipt or diagnostic leaked")
	}
}

func TestTUIInkMaterialRechecksAndNeverRetriesUncertainWrite(t *testing.T) {
	m, send, shows, has, _ := startInkTUI(t)
	send("authenticate")
	send("/as Rowan /gm ink-material review")
	m.rows = append(m.rows, m.row(m.second, "false"))
	send("/confirm-gm")
	shows("No new Ink ruling was submitted")
	shows("This control cannot replace it")
	send("/as Rowan /gm ink-material review")
	send("/confirm-gm")
	if len(m.writes) != 0 {
		t.Fatal("overwrote an existing negative ruling")
	}
	m.rows = nil
	send("/as Rowan /gm ink-material review")
	m.inactive = true
	send("/confirm-gm")
	if len(m.writes) != 0 {
		t.Fatal("wrote after actor became unavailable")
	}
	m.inactive = false

	for _, failure := range []string{"lost", "unmatched"} {
		m.rows = nil
		m.lost, m.reportDifferentRuling = failure == "lost", failure == "unmatched"
		send("/as Rowan /gm ink-material review")
		reads, writes := m.statusReads, len(m.writes)
		send("/confirm-gm")
		shows("Delivery was not confirmed")
		shows("An open ruling says materials are available")
		send("/confirm-gm")
		if len(m.writes) != writes+1 || m.statusReads != reads+2 ||
			has("Private Ink material ruling recorded.") || has("hidden ") {
			t.Fatalf("%s response led to retry, disclosure, or false success: %d writes, %d reads", failure, len(m.writes)-writes, m.statusReads-reads)
		}
	}
}

func TestTUIInkMaterialPreservesAnEarlierPendingGMRuling(t *testing.T) {
	m, send, shows, _, app := startInkTUI(t)
	send("authenticate")
	existingWrites := 0
	app().records.gm.pending = func() tea.Msg {
		existingWrites++
		return gmSavedMsg{}
	}
	send("/as Rowan /gm ink-material status")
	send("/as Rowan /gm ink-material review")
	shows("Use /confirm-gm or /cancel-gm first.")
	if app().records.gm.pending == nil || app().records.gm.inkMaterial != nil || m.statusReads != 0 || existingWrites != 0 {
		t.Fatal("Ink status or review displaced another pending GM ruling")
	}
	send("/confirm-gm")
	if existingWrites != 1 || len(m.writes) != 0 || app().records.gm.pending != nil {
		t.Fatal("GM confirmation did not complete the earlier ruling exactly once")
	}
}
