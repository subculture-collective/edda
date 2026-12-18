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
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type lightEngine interface {
	PreviewLight(context.Context, uuid.UUID, game.ActionIntent) (*game.StoredAction, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

// lightPreparedMsg answers one /light command. object is the 1-based eligible
// object chosen for a cast; zero lists the objects or reports status.
type lightPreparedMsg struct {
	stored *game.StoredAction
	status bool
	object int
	err    error
}

type lightConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

const lightUsage = "Use /light for status, /light <color> to list eligible objects, then /light <color> <number>. For a scroll use /scroll-light <item-id> <color> [number]. Use /cover-light, /uncover-light or /dismiss-light for the active Light; then /confirm-light or /cancel-light."

// updateLight handles the Light commands and their results. It reports whether
// the message belonged to Light.
func (a *App) updateLight(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case lightPreparedMsg:
		a.turnBusy = false
		a.logActionError("Light preview failed", msg.err)
		a.lightPrepared(msg)
		return nil, true
	case lightConfirmedMsg:
		a.turnBusy = false
		a.logActionError("Light confirmation failed", msg.err)
		text := "Delivery uncertain; /confirm-light retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.lightRequest = nil
			text = "Action changed; prepare Light again."
		}
		if msg.err == nil && msg.result != nil {
			a.lightRequest = nil
			text = msg.result.Narrative
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(msg.Input)
		if len(fields) == 0 || !slices.Contains([]string{"/light", "/scroll-light", "/confirm-light", "/cancel-light", "/dismiss-light", "/cover-light", "/uncover-light"}, fields[0]) {
			return nil, false
		}
		return a.submitLight(fields), true
	}
	return nil, false
}

func (a *App) submitLight(fields []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(lightEngine)
	if !ok {
		return nil
	}
	ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
	command, args := fields[0], fields[1:]
	if command != "/light" && command != "/scroll-light" && len(args) != 0 {
		a.systemSay(lightUsage)
		return nil
	}
	switch command {
	case "/cancel-light":
		a.lightRequest = nil
		a.systemSay("Light confirmation dismissed.")
		return nil
	case "/confirm-light":
		if a.lightRequest == nil {
			a.systemSay(lightUsage)
			return nil
		}
		request := *a.lightRequest
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return lightConfirmedMsg{result, err}
		}
	}

	var scroll uuid.UUID
	if command == "/scroll-light" {
		if len(args) < 2 || len(args) > 3 {
			a.systemSay(lightUsage)
			return nil
		}
		id, err := uuid.Parse(args[0])
		if err != nil || id == uuid.Nil || !slices.Contains(srd521.LightColors, strings.ToLower(args[1])) {
			a.systemSay(lightUsage)
			return nil
		}
		scroll, args = id, args[1:]
	}
	prepared := lightPreparedMsg{}
	var intent game.ActionIntent
	switch {
	case command == "/dismiss-light":
		intent.Kind = srd521.DismissLight
	case command == "/cover-light":
		intent.Kind = srd521.CoverLight
	case command == "/uncover-light":
		intent.Kind = srd521.UncoverLight
	case len(args) == 0:
		// The read-only dismissal preview carries the active Light.
		intent.Kind, prepared.status = srd521.DismissLight, true
	case len(args) <= 2:
		intent = game.ActionIntent{Kind: srd521.SpellCast, EntryID: game.LightEntryPrefix + strings.ToLower(args[0])}
		if scroll != uuid.Nil {
			intent = game.ActionIntent{Kind: srd521.ItemUse, EntryID: scroll.String() + ":light-" + strings.ToLower(args[0])}
		}
		if len(args) == 2 {
			number, err := strconv.Atoi(args[1])
			if err != nil || number < 1 {
				a.systemSay(lightUsage)
				return nil
			}
			prepared.object = number
		}
	default:
		a.systemSay(lightUsage)
		return nil
	}
	if a.lightRequest != nil && !prepared.status {
		a.systemSay("Confirm/retry or cancel the pending Light action first.")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		prepared.stored, prepared.err = se.PreviewLight(ctx, campaign, intent)
		return prepared
	}
}

func (a *App) lightPrepared(msg lightPreparedMsg) {
	if msg.err != nil || msg.stored == nil || msg.stored.Preview == nil {
		a.systemSay("Light is unavailable for this campaign's character.")
		return
	}
	preview := msg.stored.Preview
	if msg.status {
		text := preview.Reason
		if light := msg.stored.Light; light != nil {
			covered := ""
			if light.Covered {
				covered = " Covered: it sheds no light until uncovered."
			}
			text = fmt.Sprintf("Active Light on %s (%s), expires %s.%s", msg.stored.LightItem, light.Color, game.FormatCampaignTime(light.ExpiresAt), covered)
			if !preview.Available {
				text += " " + preview.Reason
			}
		}
		a.systemSay(text + " Colors: " + strings.Join(srd521.LightColors, ", ") + ". " + lightUsage)
		return
	}
	if !preview.Available {
		a.systemSay(preview.Reason)
		return
	}
	request := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
	object := ""
	if preview.Intent.Kind == srd521.SpellCast || preview.Intent.Kind == srd521.ItemUse {
		if msg.object == 0 {
			lines := []string{"Eligible objects:"}
			for i, target := range preview.Targets {
				lines = append(lines, fmt.Sprintf("%d. %s", i+1, target.Label))
			}
			color, _ := game.LightColor(preview.Intent.EntryID)
			command := "/light " + color
			if preview.Intent.Kind == srd521.ItemUse {
				id, choice, _ := strings.Cut(preview.Intent.EntryID, ":light-")
				command = "/scroll-light " + id + " " + choice
			}
			a.systemSay(strings.Join(lines, "\n") + "\nType " + command + " <number> to preview the cast. Nothing spent.")
			return
		}
		if msg.object > len(preview.Targets) {
			a.systemSay("That object number is not offered; list the eligible objects again.")
			return
		}
		target := preview.Targets[msg.object-1]
		request.TargetID, object = target.ID, " Object: "+target.Label+"."
	}
	a.lightRequest = &request
	a.systemSay("Preview only: " + strings.Join(preview.Options, " ") + object + " /confirm-light to commit; /cancel-light to dismiss.")
}

// systemSay adds a system line to the narrative view.
func (a *App) systemSay(text string) {
	if nv := a.narrativeView(); nv != nil {
		nv.AddEntry(narrative.Entry{Kind: narrative.KindSystem, Text: text})
	}
}
