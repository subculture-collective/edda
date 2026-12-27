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
		srd521.Circumstances
	}
	if !storyResult(applied, domain.RequestCheckTool, &asked) || asked.Kind == "" {
		return ""
	}
	said := strings.TrimRight(asked.Reason, ".") + "."
	for _, line := range asked.Lines() {
		said += " " + line + "."
	}
	return fmt.Sprintf("%s: %s Type /roll to prepare it, or write something else and the story goes on without it.",
		srd521.CheckLabel(asked.Kind, asked.Ability, asked.Skill), said)
}

// stagedFightNotice tells the player about the fight a story turn put in front
// of the character. It returns "" when there is none.
func stagedFightNotice(applied []engine.AppliedToolCall) string {
	type creatures []struct {
		ID   string `json:"npc_id"`
		Name string `json:"name"`
	}
	var staged struct {
		Foes         creatures `json:"foes"`
		Allies       creatures `json:"allies"`
		DistanceFeet int       `json:"distance_feet"`
		Light        string    `json:"light"`
		Underwater   string    `json:"underwater"`
	}
	if !storyResult(applied, domain.StageFightTool, &staged) || len(staged.Foes) == 0 {
		return ""
	}
	names := func(of creatures) string {
		names := make([]string, len(of))
		for i, c := range of {
			names[i] = c.Name
		}
		return strings.Join(names, ", ")
	}
	beside := ""
	if len(staged.Allies) > 0 {
		beside = " Beside you: " + names(staged.Allies) + "."
	}
	water := ""
	if staged.Underwater != "" {
		water = ", underwater"
	}
	return fmt.Sprintf("A fight is at hand: %s, %d feet away in %s light%s.%s Type /fight %s to prepare Initiative, or write something else: talk, run or hide.",
		names(staged.Foes), staged.DistanceFeet, staged.Light, water, beside, staged.Foes[0].ID)
}

// askedPaymentNotice tells the player about the price a story turn named. It
// returns "" when the turn named none.
func askedPaymentNotice(applied []engine.AppliedToolCall) string {
	var asked struct {
		Price string `json:"price"`
		Label string `json:"label"`
	}
	if !storyResult(applied, domain.AskPaymentTool, &asked) || asked.Price == "" {
		return ""
	}
	return fmt.Sprintf("A price to pay: %s for %s. Type /pay to prepare it, or write something else and keep your coins.", asked.Price, strings.TrimRight(asked.Label, "."))
}

// goodsNotice tells the player what a story turn put on offer. It returns ""
// when the turn changed nothing on offer or closed the shop.
func goodsNotice(applied []engine.AppliedToolCall) string {
	type goods []struct {
		Name  string `json:"name"`
		Price string `json:"price"`
	}
	var offered struct {
		Sells goods `json:"sells"`
		Buys  goods `json:"buys"`
	}
	if !storyResult(applied, domain.OfferGoodsTool, &offered) {
		return ""
	}
	var parts []string
	for _, list := range []struct {
		label string
		goods goods
	}{{"For sale", offered.Sells}, {"They buy", offered.Buys}} {
		if len(list.goods) == 0 {
			continue
		}
		names := make([]string, len(list.goods))
		for i, g := range list.goods {
			names[i] = fmt.Sprintf("%s (%s)", g.Name, g.Price)
		}
		parts = append(parts, list.label+": "+strings.Join(names, ", ")+".")
	}
	if len(parts) == 0 {
		return ""
	}
	return "You can trade here. " + strings.Join(parts, " ") + " Type /coins to number the offers, then /buy N or /sell N."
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
	for _, call := range applied {
		if call.Tool == domain.PlaceObjectTool {
			if text := game.PlacedObjectsText(call.Result); text != "" {
				notices = append(notices, fmt.Sprintf("In the scene: %s.", text))
			}
			continue
		}
		verb := map[string]string{domain.GiveItemTool: "You receive", domain.TakeItemTool: "You give up", domain.EndMagicTool: "Your spell ends:", domain.SpringWardTool: "Your spell takes effect:", domain.HarmWallTool: "Something happens to your wall:"}[call.Tool]
		var item struct {
			Name     string `json:"name"`
			Quantity int    `json:"quantity"`
			Reason   string `json:"reason"`
			// Person is who carries it for the character, or did.
			Person string `json:"person"`
			Curse  bool   `json:"curse"`
			// Body is one that was destroyed before it could rise.
			Body string `json:"body"`
			// Results are what a ward did to each creature, or what became of a wall.
			Results []string `json:"results"`
		}
		if verb == "" || json.Unmarshal(call.Result, &item) != nil || item.Name == "" {
			continue
		}
		name := item.Name
		if item.Person != "" {
			verb = map[string]string{domain.GiveItemTool: item.Person + " hands back", domain.TakeItemTool: "You hand " + item.Person}[call.Tool]
		}
		if item.Curse {
			verb = "A curse on you ends:"
		} else if item.Body != "" {
			verb, name = "Nothing is left of the body of", item.Body
		}
		if item.Quantity > 1 {
			name = fmt.Sprintf("%s × %d", name, item.Quantity)
		}
		notices = append(notices, strings.Join(append([]string{fmt.Sprintf("%s %s: %s.", verb, name, strings.TrimRight(item.Reason, "."))}, item.Results...), " "))
	}
	return notices
}

// storyResult reads the result of the last call of one story tool. A later call
// replaces what an earlier one left waiting.
func storyResult(applied []engine.AppliedToolCall, tool string, result any) bool {
	for _, call := range slices.Backward(applied) {
		if call.Tool == tool {
			return json.Unmarshal(call.Result, result) == nil
		}
	}
	return false
}

// storyNotices lists what a story turn did on the sheet and what it waits for.
func storyNotices(applied []engine.AppliedToolCall) []string {
	notices := rewardNotices(applied)
	for _, waiting := range []string{askedCheckNotice(applied), stagedFightNotice(applied), askedPaymentNotice(applied), goodsNotice(applied)} {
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
		for _, option := range msg.preview.Options {
			if option != "ordinary" {
				text += ". " + strings.TrimRight(option, ".")
			}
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
