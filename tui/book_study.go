package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const bookStudyHelp = "/as NAME /gm book-study list · /as NAME /gm book-study review NUMBER SKILL DC TOPIC accurate-nonfiction"

type bookStudyOwner interface {
	ReadBookStudyReview(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*engine.BookStudyReview, error)
	DeclareReviewedBookCheck(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, *engine.BookStudyReview, int, srd521.BookStudy) error
}

type bookStudyScope struct{ campaign, owner, actor uuid.UUID }
type bookStudyDraft struct {
	scope  bookStudyScope
	view   *engine.BookStudyReview
	choice int
	study  srd521.BookStudy
}
type gmBookStudyListedMsg struct {
	scope bookStudyScope
	view  *engine.BookStudyReview
}
type gmBookStudyReviewedMsg struct {
	scope bookStudyScope
	draft *bookStudyDraft
}
type gmBookStudySavedMsg struct {
	scope bookStudyScope
	saved bool
}

func parseBookStudy(args []string) (choice int, study srd521.BookStudy, ok bool) {
	if len(args) != 6 || args[0] != "review" || args[5] != "accurate-nonfiction" {
		return
	}
	choice, choiceErr := strconv.Atoi(args[1])
	dc, dcErr := strconv.Atoi(args[3])
	if choiceErr != nil || dcErr != nil || choice < 1 {
		return choice, study, false
	}
	study = srd521.BookStudy{Accurate: true, Nonfiction: true, Subject: args[4], Topic: args[4], Skill: args[2], DC: dc}
	_, ok = study.Roll()
	return
}

func (a *App) hasBookStudyScope(scope bookStudyScope) bool {
	return scope.actor != uuid.Nil && scope.campaign != uuid.Nil && scope.owner != uuid.Nil &&
		scope.campaign == dbutil.FromPgtype(a.campaign.ID) && scope.owner == a.records.gm.owner &&
		scope.owner == dbutil.FromPgtype(a.campaign.CreatedBy) && a.campaign.Status == "active" && a.campaign.RulesVersion == "srd-5.2.1"
}

func (a *App) gmBookStudy(ctx context.Context, campaign, owner uuid.UUID, args []string) tea.Cmd {
	actor, named := engine.ActorFromContext(ctx)
	scope := bookStudyScope{campaign, owner, actor}
	native, ok := a.engine.(bookStudyOwner)
	if !named || !a.hasBookStudyScope(scope) || !ok {
		a.systemSay("Select one character explicitly. " + bookStudyHelp)
		return nil
	}
	if len(args) == 1 && args[0] == "list" {
		a.records.gm.bookStudyChoices = nil
		a.turnBusy = true
		return func() tea.Msg {
			view, err := native.ReadBookStudyReview(ctx, campaign, owner, actor)
			if err != nil || !view.InScope(campaign, owner, actor) {
				view = nil
			}
			return gmBookStudyListedMsg{scope, view}
		}
	}
	choice, study, valid := parseBookStudy(args)
	if !valid {
		a.systemSay(bookStudyHelp + " · skill: arcana|history|nature|religion; DC 1–30; use a public lowercase topic such as occult-lore.")
		return nil
	}
	listed := a.records.gm.bookStudyChoices
	if !listed.InScope(campaign, owner, actor) {
		a.systemSay("List exact purchased Books for the selected character first.")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		view, err := native.ReadBookStudyReview(ctx, campaign, owner, actor)
		if err != nil || !listed.Matches(view, choice) {
			return gmBookStudyReviewedMsg{scope: scope}
		}
		return gmBookStudyReviewedMsg{scope: scope, draft: &bookStudyDraft{scope, view, choice, study}}
	}
}

func (a *App) showBookStudyList(msg gmBookStudyListedMsg) {
	if !a.hasBookStudyScope(msg.scope) {
		return
	}
	a.turnBusy = false
	if !msg.view.InScope(msg.scope.campaign, msg.scope.owner, msg.scope.actor) {
		a.systemSay("Purchased Book choices unavailable. No ruling was submitted.")
		return
	}
	actor, names, replaces := msg.view.Options()
	a.records.gm.bookStudyChoices = msg.view
	if len(names) == 0 {
		a.systemSay("No exact purchased ordinary Books were found for the selected character.")
		return
	}
	var parts []string
	for i, name := range names {
		parts = append(parts, fmt.Sprintf("%d. %s", i+1, name))
	}
	text := fmt.Sprintf("Purchased Books for %s: %s.", actor, strings.Join(parts, " · "))
	if replaces {
		text += " A pending Book ruling currently exists."
	}
	a.systemSay(text + " " + bookStudyHelp)
}

func (a *App) showBookStudyReview(msg gmBookStudyReviewedMsg) {
	if !a.hasBookStudyScope(msg.scope) {
		return
	}
	a.turnBusy = false
	p := msg.draft
	g := &a.records.gm
	if p == nil {
		g.bookStudyChoices = nil
		a.systemSay("The Book selection or pending ruling changed. List purchased Books again. No ruling was submitted.")
		return
	}
	if g.pending != nil || g.inkMaterial != nil || g.magicOfferCreation != nil || g.magicOfferWithdrawal != nil || g.bookStudyPending != nil {
		a.systemSay("Use /confirm-gm or /cancel-gm for the pending ruling first.")
		return
	}
	actor, names, replaces := p.view.Options()
	if p.choice < 1 || p.choice > len(names) {
		a.systemSay("The Book selection could not be verified. No ruling was submitted.")
		return
	}
	g.bookStudyPending = p
	text := fmt.Sprintf("Review for %s: approve %s on %s for one Intelligence (%s) check, DC %d. The topic, skill and DC enter public history. No check is rolled now.",
		actor, names[p.choice-1], p.study.Topic, p.study.Skill, p.study.DC)
	if replaces {
		text += " Confirming replaces the reviewed pending Book ruling; a newer one will not be overwritten."
	} else {
		text += " No pending Book ruling is being replaced."
	}
	a.systemSay(text + " /confirm-gm or /cancel-gm.")
}

func (a *App) submitPendingBookStudy(ctx context.Context, fields []string) (tea.Cmd, bool) {
	g := &a.records.gm
	draft := g.bookStudyPending
	if draft == nil {
		return nil, false
	}
	if !a.hasBookStudyScope(draft.scope) || len(fields) == 1 && fields[0] == "/cancel-gm" {
		g.bookStudyPending = nil
		a.systemSay("Book Study ruling dismissed. Nothing was submitted.")
		return nil, true
	}
	if len(fields) != 1 || fields[0] != "/confirm-gm" {
		a.systemSay("Use /confirm-gm or /cancel-gm for the pending Book Study ruling first.")
		return nil, true
	}
	if actor, named := engine.ActorFromContext(ctx); named && actor != draft.scope.actor {
		a.systemSay("This Book Study ruling belongs to the previewed character. Confirm without switching characters, or cancel it.")
		return nil, true
	}
	native, ok := a.engine.(bookStudyOwner)
	g.bookStudyPending, g.bookStudyChoices = nil, nil
	if !ok {
		a.systemSay("Book Study ruling unavailable.")
		return nil, true
	}
	exact := *draft
	a.turnBusy = true
	return func() tea.Msg {
		err := native.DeclareReviewedBookCheck(ctx, exact.scope.campaign, exact.scope.owner, exact.scope.actor, exact.view, exact.choice, exact.study)
		return gmBookStudySavedMsg{exact.scope, err == nil}
	}, true
}

func (a *App) showBookStudySaved(msg gmBookStudySavedMsg) {
	if !a.hasBookStudyScope(msg.scope) {
		return
	}
	a.turnBusy = false
	if msg.saved {
		a.systemSay("Book Study ruling recorded. No check was rolled. For your default character, use Consult on the carried Book outside combat.")
	} else {
		a.systemSay("Book Study delivery was not confirmed. Check public campaign history and list the current Book choices before a new review. Nothing was sent again.")
	}
}
