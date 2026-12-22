package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type bookReviewTUI struct {
	magicOfferTUI
	reads, submits int
	actorSeen      uuid.UUID
}

func (m *bookReviewTUI) ReadBookStudyReview(_ context.Context, campaign, owner, actor uuid.UUID) (*engine.BookStudyReview, error) {
	m.reads++
	if campaign != m.campaign || owner != m.owner {
		return nil, engine.ErrRulingNotFound
	}
	m.actorSeen = actor
	return nil, errors.New("hidden book read diagnostic")
}

func (m *bookReviewTUI) DeclareReviewedBookCheck(_ context.Context, campaign, owner, actor uuid.UUID, _ *engine.BookStudyReview, choice int, study srd521.BookStudy) error {
	m.submits++
	if campaign != m.campaign || owner != m.owner || actor != m.second || choice != 1 || study.Topic != "occult-lore" {
		return engine.ErrRulingNotFound
	}
	return errors.New("hidden book write diagnostic")
}

func TestTUIBookStudyParserRequiresExactAttestation(t *testing.T) {
	n, study, ok := parseBookStudy(strings.Fields("review 2 arcana 17 occult-lore accurate-nonfiction"))
	if !ok || n != 2 || study.Subject != "occult-lore" || study.Topic != study.Subject || study.Skill != "arcana" ||
		study.DC != 17 || !study.Accurate || !study.Nonfiction {
		t.Fatalf("wrong exact preview inputs: %v %+v %v", n, study, ok)
	}
	for _, body := range []string{
		"review 2 arcana 17 occult-lore", "review 2 arcana 17 occult-lore unknown",
		"review 2 deception 17 occult-lore accurate-nonfiction", "review 2 arcana 0 occult-lore accurate-nonfiction",
		"review 2 arcana 31 occult-lore accurate-nonfiction", "review 2 arcana 17 Occult-lore accurate-nonfiction",
		"review 0 arcana 17 occult-lore accurate-nonfiction", "review book-id arcana 17 occult-lore accurate-nonfiction",
		"review 2 arcana 17 occult-lore accurate-nonfiction extra",
	} {
		if _, _, ok := parseBookStudy(strings.Fields(body)); ok {
			t.Fatalf("invalid Book review parser accepted %q", body)
		}
	}
}

func TestTUIBookStudyRequiresExplicitOwnerAndPreservesPending(t *testing.T) {
	m := &bookReviewTUI{magicOfferTUI: magicOfferTUI{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New()}, campaign: uuid.New(), second: uuid.New()}}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.ID = dbutil.ToPgtype(m.campaign)
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status, u.a.campaign.RulesVersion = "active", "srd-5.2.1"
	send := func(input string) {
		t.Helper()
		out, cmd := u.a.Update(narrative.SubmitMsg{Input: input})
		u.a = out.(App)
		for cmd != nil {
			out, cmd = u.a.Update(cmd())
			u.a = out.(App)
		}
	}
	send("/as Rowan /gm book-study list")
	u.shows("GM controls unavailable")
	u.a.enableRulings(m.owner)
	send("/gm book-study list")
	send("/as Rowan /gm book-study review 1 arcana 17 occult-lore accurate-nonfiction")
	u.shows("List exact purchased Books for the selected character first")
	if m.reads != 0 {
		t.Fatal("unsigned owner, implicit actor or unlisted review performed a private read")
	}
	var prior int
	u.a.records.gm.pending = func() tea.Msg { prior++; return gmSavedMsg{} }
	send("/as Rowan /gm book-study list")
	u.shows("Use /confirm-gm or /cancel-gm first")
	if m.reads != 0 || u.a.records.gm.pending == nil || u.a.records.gm.bookStudyPending != nil {
		t.Fatal("Book command disturbed an earlier GM ruling")
	}
	send("/confirm-gm")
	if prior != 1 {
		t.Fatal("earlier GM ruling did not run exactly once")
	}
	send("/as Rowan /gm book-study list")
	u.shows("Purchased Book choices unavailable. No ruling was submitted.")
	send("/confirm-gm")
	if m.reads != 1 || m.actorSeen != m.second || m.submits != 0 ||
		strings.Contains(u.a.narrativeView().View(), "hidden book") {
		t.Fatal("failed exact actor read leaked diagnostics or staged a write")
	}
}

func TestTUIBookStudyCancelAndLostDeliveryNeverRearmsWrite(t *testing.T) {
	m := &bookReviewTUI{magicOfferTUI: magicOfferTUI{rulingMock: rulingMock{owner: uuid.New(), actor: uuid.New()}, campaign: uuid.New(), second: uuid.New()}}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.ID, u.a.campaign.CreatedBy = dbutil.ToPgtype(m.campaign), dbutil.ToPgtype(m.owner)
	u.a.campaign.Status, u.a.campaign.RulesVersion = "active", "srd-5.2.1"
	u.a.enableRulings(m.owner)
	send := func(input string) {
		t.Helper()
		out, cmd := u.a.Update(narrative.SubmitMsg{Input: input})
		u.a = out.(App)
		for cmd != nil {
			out, cmd = u.a.Update(cmd())
			u.a = out.(App)
		}
	}
	// The opaque review itself is tested through the native producer. These
	// state-machine cases exercise cancellation and an uncertain engine reply.
	draft := bookStudyDraft{
		scope: bookStudyScope{m.campaign, m.owner, m.second}, choice: 1,
		study: srd521.BookStudy{Accurate: true, Nonfiction: true, Subject: "occult-lore", Topic: "occult-lore", Skill: "arcana", DC: 15},
	}
	u.a.records.gm.bookStudyPending = &draft
	send("/cancel-gm")
	u.shows("Book Study ruling dismissed. Nothing was submitted.")
	send("/confirm-gm")
	if u.a.records.gm.bookStudyPending != nil || m.submits != 0 {
		t.Fatal("cancel submitted or preserved the Book write")
	}
	u.a.records.gm.bookStudyPending = &draft
	send("/as Mira /gm book-study list")
	send("/as Mira /confirm-gm")
	if m.reads != 0 || m.submits != 0 || u.a.records.gm.bookStudyPending != &draft {
		t.Fatal("an actor switch displaced the verified draft")
	}
	send("/confirm-gm")
	u.shows("Book Study delivery was not confirmed")
	u.shows("Nothing was sent again")
	send("/confirm-gm")
	if m.submits != 1 || u.a.records.gm.bookStudyPending != nil ||
		strings.Contains(u.a.narrativeView().View(), "hidden book write") || strings.Contains(u.a.narrativeView().View(), "Book Study ruling recorded.") {
		t.Fatal("uncertain reply rearmed, disclosed the diagnostic or implied success")
	}
}
