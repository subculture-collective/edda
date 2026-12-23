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
	var asked struct {
		Kind    string `json:"kind"`
		Ability string `json:"ability"`
		Skill   string `json:"skill"`
		Reason  string `json:"reason"`
	}
	if !storyResult(applied, domain.RequestCheckTool, &asked) || asked.Kind == "" {
		return ""
	}
	return fmt.Sprintf("%s: %s. Type /roll to prepare it, or write something else and the story goes on without it.",
		srd521.CheckLabel(asked.Kind, asked.Ability, asked.Skill), strings.TrimRight(asked.Reason, "."))
}

// stagedFightNotice tells the player about the fight a story turn put in front
// of the character. It returns "" when there is none.
func stagedFightNotice(applied []engine.AppliedToolCall) string {
	var staged struct {
		Foes []struct {
			ID   string `json:"npc_id"`
			Name string `json:"name"`
		} `json:"foes"`
		DistanceFeet int    `json:"distance_feet"`
		Light        string `json:"light"`
	}
	if !storyResult(applied, domain.StageFightTool, &staged) || len(staged.Foes) == 0 {
		return ""
	}
	names := make([]string, len(staged.Foes))
	for i, foe := range staged.Foes {
		names[i] = foe.Name
	}
	return fmt.Sprintf("A fight is at hand: %s, %d feet away in %s light. Type /fight %s to prepare Initiative, or write something else: talk, run or hide.",
		strings.Join(names, ", "), staged.DistanceFeet, staged.Light, staged.Foes[0].ID)
}

// rewardNotices tells the player what a story turn added to the sheet.
func rewardNotices(applied []engine.AppliedToolCall) []string {
	var notices []string
	var earned struct {
		XP         int    `json:"xp"`
		Quest      string `json:"quest"`
		LevelReady bool   `json:"level_ready"`
	}
	if storyResult(applied, domain.AwardExperienceTool, &earned) && earned.XP > 0 {
		text := fmt.Sprintf("You gain %d XP", earned.XP)
		if earned.Quest != "" {
			text += " for " + earned.Quest
		}
		if earned.LevelReady {
			text += ". That is enough for the next level"
		}
		notices = append(notices, text+".")
	}
	var given struct {
		Coins  string `json:"coins"`
		Reason string `json:"reason"`
	}
	if storyResult(applied, domain.GiveCoinsTool, &given) && given.Coins != "" {
		notices = append(notices, fmt.Sprintf("You receive %s: %s.", given.Coins, strings.TrimRight(given.Reason, ".")))
	}
	return notices
}

// storyResult reads the result of the first call of one story tool.
func storyResult(applied []engine.AppliedToolCall, tool string, result any) bool {
	at := slices.IndexFunc(applied, func(call engine.AppliedToolCall) bool { return call.Tool == tool })
	return at >= 0 && json.Unmarshal(applied[at].Result, result) == nil
}

// storyNotices lists what a story turn did on the sheet and what it waits for.
func storyNotices(applied []engine.AppliedToolCall) []string {
	notices := rewardNotices(applied)
	for _, waiting := range []string{askedCheckNotice(applied), stagedFightNotice(applied)} {
		if waiting != "" {
			notices = append(notices, waiting)
		}
	}
	return notices
}

// sayStoryNotices shows the waiting notices once the narration is complete.
func (a *App) sayStoryNotices() {
	for _, notice := range a.storyNotices {
		a.systemSay(notice)
	}
	a.storyNotices = nil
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
