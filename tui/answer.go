package tui

import (
	"context"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
)

const answerUsage = "Use /answer to see what waits for your choice, then /answer NUMBER to prepare an answer. " +
	"To reroll several damage dice, name them all: /answer 1 3. Then /confirm-answer or /cancel-answer."

type answerEngine interface {
	fightEngine
	WaitingChoice(context.Context, uuid.UUID) (*game.WaitingChoice, error)
}

type answerPreparedMsg struct {
	campaign uuid.UUID
	waiting  *game.WaitingChoice
	// asked says that the player named an answer; p is its preview, or nil when
	// no such answer is offered.
	asked bool
	p     *game.ActionPreview
	err   error
}

// previewAnswer reads "/answer ..." and lists what waits for the player or
// previews the answer it names.
func (a *App) previewAnswer(ctx context.Context, campaign uuid.UUID, words []string) tea.Cmd {
	se, ok := a.engine.(answerEngine)
	numbers := make([]int, len(words))
	for i, word := range words {
		n, err := strconv.Atoi(word)
		ok, numbers[i] = ok && err == nil, n
	}
	if !ok {
		a.systemSay(answerUsage)
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		m := answerPreparedMsg{campaign: campaign, asked: len(words) > 0}
		if m.waiting, m.err = se.WaitingChoice(ctx, campaign); m.err != nil || m.waiting == nil || !m.asked {
			return m
		}
		if answer, offered := m.waiting.Answer(numbers); offered {
			m.p, m.err = se.PreviewFight(ctx, campaign, game.ActionIntent{Kind: answer.Kind, EntryID: answer.EntryID})
		}
		return m
	}
}

// answerPrepared shows what waits, or holds an answer for /confirm-answer.
func (a *App) answerPrepared(m answerPreparedMsg) {
	a.turnBusy = false
	switch {
	case m.err != nil:
		a.systemSay("Could not read what waits for you.")
	case m.waiting == nil:
		a.records.waiting = ""
		a.systemSay("Nothing waits for your choice.")
	case !m.asked:
		a.records.waiting = ""
		a.showWaiting(m.waiting)
	case m.p == nil:
		a.systemSay("That number isn't offered. " + answerUsage)
	case !m.p.Available:
		a.systemSay(m.p.Reason)
	default:
		a.records.pack = &packRequest{engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: m.p.ExpectedRevision, Intent: m.p.Intent}, m.campaign, "answer"}
		a.systemSay(strings.Join(m.p.Options, " ") + " /confirm-answer or /cancel-answer")
	}
}

// showWaiting tells the player once about a choice that waits.
func (a *App) showWaiting(w *game.WaitingChoice) {
	text := ""
	if w != nil {
		text = w.String()
	}
	if text != "" && text != a.records.waiting {
		a.systemSay(text + "\nRun /answer NUMBER to choose.")
	}
	a.records.waiting = text
}
