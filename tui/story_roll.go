package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type askedCheckEngine interface {
	PreviewAskedCheck(context.Context, uuid.UUID) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

type rollPreparedMsg struct {
	preview *game.ActionPreview
	err     error
}

type rollConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

const rollUsage = "When the story asks for a check, use /roll to prepare it; then /confirm-roll or /cancel-roll."

// askedCheckNotice tells the player about the check a story turn asked for. It
// returns "" when the turn asked for none.
func askedCheckNotice(applied []engine.AppliedToolCall) string {
	at := slices.IndexFunc(applied, func(call engine.AppliedToolCall) bool { return call.Tool == domain.RequestCheckTool })
	if at < 0 {
		return ""
	}
	var asked struct {
		Kind    string `json:"kind"`
		Ability string `json:"ability"`
		Skill   string `json:"skill"`
		Reason  string `json:"reason"`
	}
	if json.Unmarshal(applied[at].Result, &asked) != nil || asked.Kind == "" {
		return ""
	}
	return fmt.Sprintf("%s: %s. Type /roll to prepare it, or write something else and the story goes on without it.",
		srd521.CheckLabel(asked.Kind, asked.Ability, asked.Skill), strings.TrimRight(asked.Reason, "."))
}

// sayAskedCheck shows the waiting notice once the narration is complete.
func (a *App) sayAskedCheck() {
	if a.askedNotice != "" {
		a.systemSay(a.askedNotice)
		a.askedNotice = ""
	}
}

// updateRoll handles the commands that roll the check the story asked for. It
// reports whether the message belonged to them.
func (a *App) updateRoll(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case rollPreparedMsg:
		a.turnBusy = false
		a.logActionError("Asked check preview failed", msg.err)
		if msg.err != nil || msg.preview == nil {
			a.systemSay("The roll could not be prepared. " + rollUsage)
			return nil, true
		}
		if !msg.preview.Available {
			a.systemSay(msg.preview.Reason)
			return nil, true
		}
		intent := msg.preview.Intent
		request := &engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: msg.preview.ExpectedRevision, Intent: intent}
		if intent.Kind == srd521.SavingThrow {
			request.TargetID = intent.ActorID
		}
		a.rollRequest = request
		text := "Preview only: " + srd521.CheckLabel(intent.Kind, intent.Ability, intent.Skill)
		if msg.preview.Modifier != nil {
			text += fmt.Sprintf(" at %+d", msg.preview.Modifier.Value)
		}
		a.systemSay(text + ". /confirm-roll to roll; /cancel-roll to dismiss.")
		return nil, true
	case rollConfirmedMsg:
		a.turnBusy = false
		a.logActionError("Asked check confirmation failed", msg.err)
		text := "Delivery uncertain; /confirm-roll retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.rollRequest = nil
			text = "Action changed; /roll to prepare it again."
		}
		if msg.err == nil && msg.result != nil {
			a.rollRequest = nil
			text = msg.result.Narrative
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		input := strings.TrimSpace(msg.Input)
		if !slices.Contains([]string{"/roll", "/confirm-roll", "/cancel-roll"}, input) {
			return nil, false
		}
		return a.submitRoll(input), true
	}
	return nil, false
}

func (a *App) submitRoll(command string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(askedCheckEngine)
	if !ok {
		return nil
	}
	ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
	switch command {
	case "/cancel-roll":
		a.rollRequest = nil
		a.systemSay("Roll dismissed; nothing was rolled.")
		return nil
	case "/confirm-roll":
		if a.rollRequest == nil {
			a.systemSay(rollUsage)
			return nil
		}
		request := *a.rollRequest
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return rollConfirmedMsg{result, err}
		}
	}
	if a.rollRequest != nil {
		a.systemSay("Confirm/retry or cancel the pending roll first.")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		preview, err := se.PreviewAskedCheck(ctx, campaign)
		return rollPreparedMsg{preview, err}
	}
}
