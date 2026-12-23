package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

// craftEngine prepares and confirms crafting actions for the owner's character.
type craftEngine interface {
	CraftState(context.Context, uuid.UUID) (*srd521.SheetCrafting, error)
	PreviewCraftAction(context.Context, uuid.UUID, game.ActionIntent) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

type craftStateMsg struct {
	state *srd521.SheetCrafting
	err   error
}

type craftPreparedMsg struct {
	preview *game.ActionPreview
	// notice replaces the preview when the command could not be prepared.
	notice string
	err    error
}

type craftConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

const (
	craftUsage     = "Crafting: /craft · /make N [COINS] [with H …] · /workday P [DAY]; N, H and P are the numbers /craft lists; the preview picks coins that fit, or write them as 2pp 5gp; then /confirm-craft or /cancel-craft."
	noCraftingText = "Nothing about crafting applies to this character: it has no project and no crafting tool or tool proficiency."
)

var craftCommands = []string{"/craft", "/make", "/workday", "/confirm-craft", "/cancel-craft"}

// updateCrafting handles the crafting commands and their results. It reports
// whether the message belonged to them.
func (a *App) updateCrafting(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case craftStateMsg:
		a.turnBusy = false
		if msg.err != nil {
			a.craftFailed("read crafting", msg.err)
			return nil, true
		}
		if msg.state == nil {
			a.systemSay(noCraftingText)
			return nil, true
		}
		a.systemSay(describeCrafting(msg.state))
		return nil, true
	case craftPreparedMsg:
		a.turnBusy = false
		a.craftPrepared(msg)
		return nil, true
	case craftConfirmedMsg:
		a.turnBusy = false
		text := "Delivery uncertain; /confirm-craft retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.craftRequest = nil
			text = "Action changed; prepare it again."
		}
		if msg.err == nil && msg.result != nil {
			a.craftRequest = nil
			text = msg.result.Narrative
		} else if msg.err != nil && !errors.Is(msg.err, engine.ErrActionRefresh) {
			a.logger().Error("confirm crafting action", "error", logging.Redact(msg.err.Error()))
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(strings.ToLower(msg.Input))
		if len(fields) == 0 || !slices.Contains(craftCommands, fields[0]) {
			return nil, false
		}
		return a.submitCrafting(fields), true
	}
	return nil, false
}

func (a *App) craftFailed(action string, err error) {
	if err != nil {
		a.logger().Error(action, "error", logging.Redact(err.Error()))
	}
	a.systemSay("Crafting is unavailable for this campaign's character.")
}

// craftCommand is one parsed preview request. The numbers are those /craft
// lists; day is zero for the campaign clock's current day.
type craftCommand struct {
	kind                 string
	option, project, day int
	helpers              []int
	coins                *srd521.CoinTender
}

func parseCraftCommand(fields []string) (craftCommand, error) {
	var c craftCommand
	command, args := fields[0], fields[1:]
	positive := func(text string) (int, error) {
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 {
			return 0, errors.New("expected a positive number")
		}
		return n, nil
	}
	if len(args) == 0 {
		return c, errors.New("missing number")
	}
	var err error
	switch command {
	case "/make":
		c.kind = srd521.CraftStart
		if c.option, err = positive(args[0]); err != nil {
			return c, err
		}
		args = args[1:]
		if i := slices.Index(args, "with"); i >= 0 {
			if i == len(args)-1 {
				return c, errors.New("name the helpers after with")
			}
			for _, word := range args[i+1:] {
				n, err := positive(word)
				if err != nil {
					return c, err
				}
				c.helpers = append(c.helpers, n)
			}
			args = args[:i]
		}
		c.coins, err = parseCoinWords(args, false)
		return c, err
	case "/workday":
		c.kind = srd521.CraftWorkday
		if len(args) > 2 {
			return c, errors.New("name the project and the day")
		}
		if c.project, err = positive(args[0]); err != nil {
			return c, err
		}
		if len(args) == 2 {
			c.day, err = positive(args[1])
		}
		return c, err
	}
	return c, errors.New("unknown command")
}

// openProjects are the projects /craft numbers.
func openProjects(state *srd521.SheetCrafting) []srd521.SheetCraftProject {
	out := []srd521.SheetCraftProject{}
	for _, p := range state.Projects {
		if !p.Completed {
			out = append(out, p)
		}
	}
	return out
}

// resolve turns the listed numbers into the intent the web client would send.
func (c craftCommand) resolve(state *srd521.SheetCrafting) (game.ActionIntent, error) {
	intent := game.ActionIntent{Kind: c.kind}
	if c.kind == srd521.CraftWorkday {
		projects := openProjects(state)
		if c.project > len(projects) {
			return intent, errors.New("No such open project. /craft lists them.")
		}
		day := c.day
		if day == 0 {
			day = state.Day
		}
		intent.EntryID = projects[c.project-1].ID
		intent.Craft = &game.CraftSelection{Day: day, Hours: srd521.CraftWorkdayHours}
		return intent, nil
	}
	if c.option > len(state.Options) {
		return intent, errors.New("No such product. /craft lists them.")
	}
	intent.EntryID, intent.Coins = state.Options[c.option-1].Product, c.coins
	for _, n := range c.helpers {
		if n > len(state.Assistants) {
			return intent, errors.New("No such assistant. /craft lists them.")
		}
		id, err := uuid.Parse(state.Assistants[n-1].ID)
		if err != nil {
			return intent, err
		}
		if intent.Craft == nil {
			intent.Craft = &game.CraftSelection{}
		}
		intent.Craft.Assistants = append(intent.Craft.Assistants, id)
	}
	return intent, nil
}

func (a *App) submitCrafting(fields []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(craftEngine)
	if !ok {
		return nil
	}
	ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
	switch fields[0] {
	case "/craft":
		if len(fields) != 1 {
			a.systemSay(craftUsage)
			return nil
		}
		a.turnBusy = true
		return func() tea.Msg {
			state, err := se.CraftState(ctx, campaign)
			return craftStateMsg{state, err}
		}
	case "/cancel-craft":
		a.craftRequest = nil
		a.systemSay("Crafting confirmation dismissed. Nothing was paid or recorded.")
		return nil
	case "/confirm-craft":
		if a.craftRequest == nil {
			a.systemSay(craftUsage)
			return nil
		}
		request := *a.craftRequest
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return craftConfirmedMsg{result, err}
		}
	}
	if a.craftRequest != nil {
		a.systemSay("Confirm/retry or cancel the pending crafting action first.")
		return nil
	}
	command, err := parseCraftCommand(fields)
	if err != nil {
		a.systemSay(craftUsage)
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		state, err := se.CraftState(ctx, campaign)
		if err != nil {
			return craftPreparedMsg{err: err}
		}
		if state == nil {
			return craftPreparedMsg{notice: noCraftingText}
		}
		intent, err := command.resolve(state)
		if err != nil {
			return craftPreparedMsg{notice: err.Error()}
		}
		preview, err := se.PreviewCraftAction(ctx, campaign, intent)
		return craftPreparedMsg{preview: preview, err: err}
	}
}

func (a *App) craftPrepared(msg craftPreparedMsg) {
	if msg.notice != "" {
		a.systemSay(msg.notice)
		return
	}
	if msg.err != nil || msg.preview == nil {
		a.craftFailed("prepare crafting action", msg.err)
		return
	}
	preview := msg.preview
	if !preview.Available {
		a.systemSay(strings.TrimSpace(strings.Join(preview.Options, " ") + " Unavailable: " + preview.Reason))
		return
	}
	a.craftRequest = &engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
	a.systemSay("Preview only: " + strings.Join(preview.Options, " ") + " /confirm-craft to commit; /cancel-craft to dismiss.")
}

// describeCrafting lists the products, helpers, open projects and disclosed
// rulings the sheet shows.
func describeCrafting(state *srd521.SheetCrafting) string {
	lines := []string{fmt.Sprintf("Crafting · campaign day %d.", state.Day)}
	for i, o := range state.Options {
		detail := o.Unavailable
		if detail != "" {
			detail = "unavailable alone: " + detail
		} else {
			days := fmt.Sprintf("%d workdays", o.Days)
			switch o.Days {
			case 0:
				days = "day count set by the GM, not disclosed"
			case 1:
				days = "1 workday"
			}
			detail = srd521.FormatCoinValue(o.CostCP) + ", " + days
		}
		lines = append(lines, fmt.Sprintf("Product %d. %s: %s. /make %d", i+1, o.Name, detail, i+1))
	}
	for i, h := range state.Assistants {
		lines = append(lines, fmt.Sprintf("Helper %d. %s. /make N with %d", i+1, h.Name, i+1))
	}
	for i, p := range openProjects(state) {
		progress := fmt.Sprintf("%d recorded of %d", len(p.Workdays), p.RequiredDays)
		if p.RequiredDays == 0 {
			progress = fmt.Sprintf("%d recorded, day count not disclosed", len(p.Workdays))
		}
		lines = append(lines, fmt.Sprintf("Project %d. %s by %s, started day %d: workdays %s. /workday %d DAY", i+1, p.Name, strings.Join(p.Participants, ", "), p.StartedDay, progress, i+1))
	}
	for _, r := range state.Rulings {
		lines = append(lines, fmt.Sprintf("GM ruling for %s: %s.", r.Product, r.Text))
	}
	return strings.Join(lines, "\n")
}
