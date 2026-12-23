package tui

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type beastSpeechTUI interface {
	CurrentBeastSpeechActor(context.Context, uuid.UUID) (uuid.UUID, error)
	PreviewBeastSpeech(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) ([]engine.BeastSpeechChoice, error)
	ConfirmBeastSpeech(context.Context, uuid.UUID, uuid.UUID, engine.BeastSpeechRequest) (engine.BeastSpeechReceipt, error)
}
type beastSpeechPrepared struct {
	options []engine.BeastSpeechChoice
	draft   *engine.BeastSpeechRequest
	err     error
}
type beastSpeechConfirmed struct {
	receipt engine.BeastSpeechReceipt
	err     error
}

func (a *App) updateBeastSpeech(msg tea.Msg) (tea.Cmd, bool) {
	g := &a.records.gm
	switch m := msg.(type) {
	case beastSpeechPrepared:
		a.turnBusy = false
		if m.err != nil {
			a.systemSay("No known ruled Beast conversation is available with this active spell.")
			return nil, true
		}
		if m.draft != nil {
			g.beastSpeech = m.draft
			a.systemSay("Conversation prepared. /confirm-beast-speech or /cancel-beast-speech.")
		} else {
			if len(m.options) == 0 {
				a.systemSay("No known ruled Beast conversation is available here.")
			}
			for i, t := range m.options {
				body := fmt.Sprintf("%d. %s. Speak with it, or use an offered Influence skill.", i+1, t.Name)
				for _, k := range []string{"animal-handling", "deception", "intimidation", "performance", "persuasion"} {
					if request, ok := t.Influence[k]; ok {
						body += " " + k + ": " + request
					}
				}
				a.systemSay(body)
			}
		}
		return nil, true
	case beastSpeechConfirmed:
		a.turnBusy = false
		if m.err != nil {
			var refusal engine.RulingRefusal
			if errors.Is(m.err, engine.ErrActionRefresh) || errors.Is(m.err, engine.ErrActionIDConflict) || errors.As(m.err, &refusal) {
				g.beastSpeech = nil
				if refusal.Reason != "" {
					a.systemSay(refusal.Reason)
				} else {
					a.systemSay("Conversation changed or is unavailable. Prepare it again.")
				}
			} else {
				a.systemSay("Delivery uncertain. /confirm-beast-speech retries the same action.")
			}
			return nil, true
		}
		g.beastSpeech = nil
		if m.receipt.Check != nil {
			a.systemSay(strings.TrimSpace(fmt.Sprintf("Influence check: %d. %s", m.receipt.Check.Total, m.receipt.Check.Luck.Note())))
		}
		if len(m.receipt.Perceptions) == 0 {
			a.systemSay("The Beast did not share any observations.")
		}
		for _, text := range m.receipt.Perceptions {
			a.systemSay(text)
		}
		return nil, true
	case narrative.SubmitMsg:
		f := strings.Fields(m.Input)
		if len(f) == 0 || (f[0] != "/beast-speech" && f[0] != "/confirm-beast-speech" && f[0] != "/cancel-beast-speech") {
			return nil, false
		}
		if a.turnBusy {
			return nil, true
		}
		service, ok := a.engine.(beastSpeechTUI)
		if !ok || g.owner == uuid.Nil || g.owner != dbutil.FromPgtype(a.campaign.CreatedBy) {
			a.systemSay("Beast conversation is unavailable.")
			return nil, true
		}
		campaign, owner, ctx := dbutil.FromPgtype(a.campaign.ID), g.owner, a.ctx
		switch f[0] {
		case "/cancel-beast-speech":
			g.beastSpeech = nil
			a.systemSay("Beast conversation canceled.")
			return nil, true
		case "/confirm-beast-speech":
			if g.beastSpeech == nil {
				a.systemSay("Prepare a Beast conversation first.")
				return nil, true
			}
			r := *g.beastSpeech
			a.turnBusy = true
			return func() tea.Msg {
				x, err := service.ConfirmBeastSpeech(ctx, campaign, owner, r)
				return beastSpeechConfirmed{x, err}
			}, true
		}
		if g.beastSpeech != nil {
			a.systemSay("Confirm or cancel the prepared Beast conversation first.")
			return nil, true
		}
		number, skill := 0, ""
		if len(f) > 3 {
			a.systemSay("Use /beast-speech or /beast-speech NUMBER [skill].")
			return nil, true
		}
		if len(f) > 1 {
			var err error
			number, err = strconv.Atoi(f[1])
			if err != nil || number < 1 {
				a.systemSay("Choose one of the listed Beasts.")
				return nil, true
			}
		}
		if len(f) == 3 {
			skill = f[2]
		}
		a.turnBusy = true
		return func() tea.Msg {
			actor, err := service.CurrentBeastSpeechActor(ctx, campaign)
			if err != nil {
				return beastSpeechPrepared{err: err}
			}
			opts, err := service.PreviewBeastSpeech(ctx, campaign, owner, actor)
			if err != nil || number == 0 {
				return beastSpeechPrepared{options: opts, err: err}
			}
			if number > len(opts) {
				return beastSpeechPrepared{err: engine.ErrActionRefresh}
			}
			opt := opts[number-1]
			if skill != "" && opt.Influence[skill] == "" {
				return beastSpeechPrepared{err: engine.ErrActionRefresh}
			}
			return beastSpeechPrepared{draft: &engine.BeastSpeechRequest{Actor: actor, Target: opt.Target, ID: uuid.New(), Revision: opt.Revision, Skill: skill}}
		}, true
	}
	return nil, false
}
