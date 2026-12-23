package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type creationChoiceEngine interface {
	CreationChoices(context.Context, uuid.UUID) ([]srd521.CreationChoice, error)
	PreviewCreationChoice(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

type creationChoicesMsg struct {
	results []string
	choices []srd521.CreationChoice
	err     error
}

type creationChoicePreparedMsg struct {
	preview *game.ActionPreview
	err     error
}

type creationChoiceConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

const (
	creationChoiceUsage = "Starting equipment, subclass, feats, Warlock choices and species trait actions: /choices lists the open options; /choose NAME previews one; then /confirm-choice or /cancel-choice. Each is chosen once, except species trait actions. Gift of the Protectors uses /choose protectors/write/CHARACTER_ID or /choose protectors/erase/CHARACTER_ID."
	noCreationChoices   = "No starting equipment, subclass, spell or feat choice is open for this character. New ones open when it gains a level."
	// equipmentWaiting leads a new character to its one unfinished choice.
	equipmentWaiting = "Choose your starting equipment to finish your character. /choices lists the packages, /choose NAME previews one and /confirm-choice takes it. Until then the character has no Armor Class, attacks, spells or class features."
)

// updateCreationChoice handles the creation choice commands and their results.
// It reports whether the message belonged to them.
func (a *App) updateCreationChoice(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case creationChoicesMsg:
		a.turnBusy = false
		a.logActionError("creation choice list failed", msg.err)
		switch {
		case msg.err != nil:
			a.systemSay("Creation choices are unavailable for this campaign's character.")
		case len(msg.choices) == 0 && len(msg.results) == 0:
			a.systemSay(noCreationChoices)
		default:
			lines := msg.results
			for _, choice := range msg.choices {
				lines = append(lines, fmt.Sprintf("/choose %s: %s", choice.EntryID, choice.Label))
			}
			footer := "Each choice is taken once."
			for _, choice := range msg.choices {
				if choice.Kind == srd521.LongRest {
					footer = "Origin choices are made once. Preview a Long Rest to check its availability."
					break
				}
			}
			// A species trait's action is no one-time choice.
			species := func(c srd521.CreationChoice) bool { return c.Kind == srd521.SpeciesAction }
			if slices.ContainsFunc(msg.choices, species) {
				const again = "You can take a species trait's action again."
				if footer += " " + again; !slices.ContainsFunc(msg.choices, func(c srd521.CreationChoice) bool { return !species(c) }) {
					footer = again
				}
			}
			a.systemSay(strings.Join(lines, "\n") + "\n" + footer)
		}
		return nil, true
	case creationChoicePreparedMsg:
		a.turnBusy = false
		a.logActionError("creation choice preview failed", msg.err)
		switch {
		case msg.err != nil:
			a.systemSay("Creation choices are unavailable for this campaign's character.")
		case msg.preview == nil:
			a.systemSay("No open choice has that name. " + creationChoiceUsage)
		case !msg.preview.Available:
			a.systemSay(msg.preview.Reason)
		default:
			a.creationChoiceRequest = &engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: msg.preview.ExpectedRevision, Intent: msg.preview.Intent}
			a.systemSay("Preview only: " + strings.Join(msg.preview.Options, " ") + " /confirm-choice to save it; /cancel-choice to dismiss.")
		}
		return nil, true
	case creationChoiceConfirmedMsg:
		a.turnBusy = false
		a.logActionError("creation choice confirmation failed", msg.err)
		text := "Delivery uncertain; /confirm-choice retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.creationChoiceRequest = nil
			text = "Action changed; preview the choice again."
		}
		if msg.err == nil && msg.result != nil {
			a.creationChoiceRequest = nil
			text = msg.result.Narrative
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(msg.Input)
		if len(fields) == 0 || !slices.Contains([]string{"/choices", "/choose", "/confirm-choice", "/cancel-choice"}, fields[0]) {
			return nil, false
		}
		return a.submitCreationChoice(fields), true
	}
	return nil, false
}

func (a *App) submitCreationChoice(fields []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(creationChoiceEngine)
	if !ok {
		return nil
	}
	arguments := 1
	if fields[0] == "/choose" {
		arguments = 2
	}
	if len(fields) != arguments {
		a.systemSay(creationChoiceUsage)
		return nil
	}
	ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
	switch fields[0] {
	case "/cancel-choice":
		a.creationChoiceRequest = nil
		a.systemSay("Choice dismissed; nothing was saved.")
		return nil
	case "/confirm-choice":
		if a.creationChoiceRequest == nil {
			a.systemSay(creationChoiceUsage)
			return nil
		}
		request := *a.creationChoiceRequest
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return creationChoiceConfirmedMsg{result, err}
		}
	}
	if a.creationChoiceRequest != nil {
		a.systemSay("Confirm/retry or cancel the pending choice first.")
		return nil
	}
	a.turnBusy = true
	if fields[0] == "/choices" {
		return func() tea.Msg {
			choices, err := se.CreationChoices(ctx, campaign)
			var results []string
			if reader, ok := se.(interface {
				OriginResults(context.Context, uuid.UUID) ([]string, error)
			}); ok && err == nil {
				results, err = reader.OriginResults(ctx, campaign)
			}
			return creationChoicesMsg{results, choices, err}
		}
	}
	entry := strings.ToLower(fields[1])
	return func() tea.Msg {
		preview, err := se.PreviewCreationChoice(ctx, campaign, entry)
		return creationChoicePreparedMsg{preview, err}
	}
}
