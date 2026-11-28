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

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type guardiansEngine interface {
	PreviewSpiritGuardians(context.Context, uuid.UUID, game.ActionIntent) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

// guardiansPreparedMsg answers /spirit-guardians and /guardians. For a cast,
// picks holds the 1-based designated creatures and choose reports that the
// player made the choice, which may be none.
type guardiansPreparedMsg struct {
	preview *game.ActionPreview
	picks   []int
	choose  bool
	err     error
}

type guardiansConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

const guardiansUsage = "Use /spirit-guardians <slot> to list creatures, then /spirit-guardians <slot> none (or numbers of creatures to leave unaffected); /guardians approach|retreat|move|end-turn|decline for your encounter turn; then /confirm-spirit-guardians or /cancel-spirit-guardians."

var guardiansMoves = map[string]string{"approach": combat.EncounterApproach, "retreat": combat.EncounterRetreat, "move": combat.EncounterMove, "end-turn": combat.EncounterEndTurn, "decline": combat.EncounterDecline}

// updateSpiritGuardians handles the Spirit Guardians commands and their
// results. It reports whether the message belonged to them.
func (a *App) updateSpiritGuardians(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case guardiansPreparedMsg:
		a.turnBusy = false
		a.guardiansPrepared(msg)
		return nil, true
	case guardiansConfirmedMsg:
		a.turnBusy = false
		text := "Delivery uncertain; /confirm-spirit-guardians retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.guardiansRequest = nil
			text = "Action changed; preview it again."
		}
		if msg.err == nil && msg.result != nil {
			a.guardiansRequest = nil
			text = msg.result.Narrative
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(msg.Input)
		if len(fields) == 0 || !slices.Contains([]string{"/spirit-guardians", "/guardians", "/confirm-spirit-guardians", "/cancel-spirit-guardians"}, fields[0]) {
			return nil, false
		}
		return a.submitSpiritGuardians(fields), true
	}
	return nil, false
}

// parseGuardians reads a preview command into the intent it names and, for a
// cast, the creatures chosen as unaffected.
func parseGuardians(command string, args []string) (intent game.ActionIntent, picks []int, choose, ok bool) {
	if command == "/guardians" {
		if len(args) != 1 || guardiansMoves[args[0]] == "" {
			return intent, nil, false, false
		}
		return game.ActionIntent{Kind: guardiansMoves[args[0]]}, nil, false, true
	}
	intent = game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.SpiritGuardians}
	if len(args) == 1 && args[0] == "include-self" {
		intent.EntryID, intent.SlotLevel = srd521.SpiritGuardiansIncludeCaster, srd521.SpiritGuardiansMinSlot
		return intent, nil, false, true
	}
	if len(args) == 0 {
		return intent, nil, false, false
	}
	slot, err := strconv.Atoi(args[0])
	if err != nil || slot < 1 || slot > 9 {
		return intent, nil, false, false
	}
	intent.SlotLevel = slot
	if len(args) == 2 && args[1] == "none" {
		return intent, nil, true, true
	}
	for _, arg := range args[1:] {
		number, err := strconv.Atoi(arg)
		if err != nil || number < 1 || slices.Contains(picks, number) {
			return intent, nil, false, false
		}
		picks = append(picks, number)
	}
	return intent, picks, len(picks) > 0, true
}

func (a *App) submitSpiritGuardians(fields []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(guardiansEngine)
	if !ok {
		return nil
	}
	ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
	command, args := fields[0], fields[1:]
	switch command {
	case "/cancel-spirit-guardians":
		if len(args) != 0 {
			a.systemSay(guardiansUsage)
			return nil
		}
		a.guardiansRequest = nil
		a.systemSay("Dismissed; nothing was rolled, moved or spent.")
		return nil
	case "/confirm-spirit-guardians":
		if len(args) != 0 || a.guardiansRequest == nil {
			a.systemSay(guardiansUsage)
			return nil
		}
		request := *a.guardiansRequest
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return guardiansConfirmedMsg{result, err}
		}
	}
	intent, picks, choose, valid := parseGuardians(command, args)
	if !valid {
		a.systemSay(guardiansUsage)
		return nil
	}
	if a.guardiansRequest != nil {
		a.systemSay("Confirm/retry or cancel the pending Spirit Guardians action first.")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		preview, err := se.PreviewSpiritGuardians(ctx, campaign, intent)
		return guardiansPreparedMsg{preview, picks, choose, err}
	}
}

func (a *App) guardiansPrepared(msg guardiansPreparedMsg) {
	if msg.err != nil || msg.preview == nil {
		a.systemSay("Spirit Guardians is unavailable for this campaign.")
		return
	}
	preview := msg.preview
	if !preview.Available {
		a.systemSay(strings.TrimSpace(preview.Reason))
		return
	}
	request := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
	suffix := ""
	if preview.Intent.EntryID == srd521.SpiritGuardians {
		// The cast's list marks the choices the server refuses, with reasons.
		if !msg.choose {
			lines := []string{"Creatures you may leave unaffected:"}
			for i, target := range preview.Targets {
				line := fmt.Sprintf("%d. %s", i+1, target.Label)
				if target.UnavailableReason != "" {
					line += " (unavailable: " + target.UnavailableReason + ")"
				}
				lines = append(lines, line)
			}
			a.systemSay(strings.Join(lines, "\n") + "\nNothing spent. " + guardiansUsage)
			return
		}
		names := make([]string, 0, len(msg.picks))
		for _, number := range msg.picks {
			if number > len(preview.Targets) {
				a.systemSay("That number is not offered; list them again with /spirit-guardians <slot>.")
				return
			}
			target := preview.Targets[number-1]
			if target.UnavailableReason != "" {
				a.systemSay(target.UnavailableReason)
				return
			}
			request.TargetIDs = append(request.TargetIDs, target.ID)
			names = append(names, target.Label)
		}
		if len(names) == 0 {
			names = []string{"none"}
		}
		suffix = " Unaffected: " + strings.Join(names, ", ") + "."
	}
	a.guardiansRequest = &request
	a.systemSay("Preview only: " + strings.Join(preview.Options, " ") + suffix + " /confirm-spirit-guardians to commit; /cancel-spirit-guardians to dismiss.")
}
