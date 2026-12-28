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

type seekingDecisionEngine interface {
	PreviewSeekingDecision(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
}

type spellEngine interface {
	PreviewSpellCohort(context.Context, uuid.UUID, string, int) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

// spellPreparedMsg answers /spell; picks holds the 1-based target numbers, or
// none to list the offered targets.
type spellPreparedMsg struct {
	preview    *game.ActionPreview
	picks      []int
	prayerDice map[int]int
	err        error
}

type spellConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

// fromCompanion casts from the space of the companion that the Warlock is linked to.
const fromCompanion = "from=companion"

const spellUsage = "Use /spell <spell>[:<option>] [slot=<level>] to list targets, then add their numbers. Linked to a companion with Gaze of Two Minds, add from=companion to cast from its space. A scroll is /spell scroll:<item ID>[:<option>], with no slot, and a charged wand /spell item:<item ID>:<spell>[:<option>] [slot=<level>]. Add fast-hands to use the item with a Thief's Bonus Action, and into=<item ID> to cast your own spell into an item that stores spells. A Wish duplicates a spell with /spell wish:<spell>[:<option>], from its scroll with /spell scroll:<item ID>:<spell>[:<option>], or from a ring with /spell item:<item ID>:<spell>[:<option>]. Careful Spell: append +careful-spell and use protect=1,2 to choose listed recipients. With active Sorcery Incarnate, append +careful-spell+heightened-spell to burning-hands and add heighten=N. Prefix one option with free- to request Arcane Apotheosis on your own turn. Heightened Hold: append +heightened-spell and use heighten=1. An Evoker may add sculpt=1,2 to protect listed creatures, and overchannel; then /confirm-spell or /cancel-spell."

// withFastHands uses an item with the Bonus Action of a Thief's Fast Hands.
const withFastHands = srd521.FastHandsEntry

// previewQuick previews the same use of an item with Fast Hands.
func previewQuick(ctx context.Context, source any, campaign uuid.UUID, own *game.ActionPreview) (*game.ActionPreview, error) {
	se, ok := source.(fightEngine)
	if !ok {
		return own, nil
	}
	intent := own.Intent
	if item, missiles, wand := strings.Cut(intent.EntryID, ":missiles-"); wand {
		intent.EntryID = item + ":" + srd521.FastHandsEntry + ":missiles-" + missiles
	} else {
		intent.FastHands = true
	}
	return se.PreviewFight(ctx, campaign, intent)
}

// updateSpell handles the spell cohort commands and their results. It reports
// whether the message belonged to them.
func (a *App) updateSpell(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case spellPreparedMsg:
		a.turnBusy = false
		a.spellPrepared(msg)
		if msg.err == nil && msg.preview != nil {
			a.sceneAsked(msg.preview)
		}
		return nil, true
	case spellConfirmedMsg:
		a.turnBusy = false
		text := "Delivery uncertain; /confirm-spell retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.spellRequest = nil
			text = "Action changed; prepare the spell again."
		}
		if msg.err == nil && msg.result != nil {
			a.spellRequest = nil
			text = msg.result.Narrative
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(msg.Input)
		if len(fields) == 0 || !slices.Contains([]string{"/spell", "/confirm-spell", "/cancel-spell", "/seeking-reroll", "/seeking-decline", "/empowered-reroll", "/empowered-decline"}, fields[0]) {
			return nil, false
		}
		return a.submitSpell(fields), true
	}
	return nil, false
}

func (a *App) submitSpell(fields []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(spellEngine)
	if !ok {
		return nil
	}
	ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
	command, args := fields[0], fields[1:]
	if command == "/empowered-reroll" || command == "/empowered-decline" {
		source, ok := a.engine.(seekingDecisionEngine)
		if !ok {
			a.systemSay("Empowered Spell choices are unavailable.")
			return nil
		}
		choice := srd521.EmpoweredAccept
		if command == "/empowered-reroll" && len(args) == 1 {
			choice = srd521.EmpoweredDecision + ":" + args[0]
		} else if command != "/empowered-decline" || len(args) != 0 {
			a.systemSay("Use /empowered-reroll 1,2 (distinct damage die numbers in ascending order) or /empowered-decline.")
			return nil
		}
		a.spellRequest = nil
		a.turnBusy = true
		return func() tea.Msg {
			p, err := source.PreviewSeekingDecision(ctx, campaign, choice)
			return spellPreparedMsg{preview: p, err: err}
		}
	}
	if command == "/seeking-reroll" || command == "/seeking-decline" {
		source, ok := a.engine.(seekingDecisionEngine)
		if !ok {
			a.systemSay("Seeking Spell choices are unavailable.")
			return nil
		}
		choice := srd521.SeekingDecision
		if command == "/seeking-decline" && len(args) == 0 {
			choice = srd521.RollAccept
		} else if command == "/seeking-reroll" && len(args) == 1 && args[0] == "first" {
			choice = srd521.SeekingFirst
		} else if command == "/seeking-reroll" && len(args) == 1 && args[0] == "second" {
			choice = srd521.SeekingSecond
		} else if command != "/seeking-reroll" || len(args) != 0 {
			a.systemSay("Use /seeking-reroll [first|second] or /seeking-decline.")
			return nil
		}
		a.spellRequest = nil
		a.turnBusy = true
		return func() tea.Msg {
			p, err := source.PreviewSeekingDecision(ctx, campaign, choice)
			return spellPreparedMsg{preview: p, err: err}
		}
	}
	if command != "/spell" {
		switch {
		case len(args) != 0 || (command == "/confirm-spell" && a.spellRequest == nil):
			a.systemSay(spellUsage)
		case command == "/cancel-spell":
			a.spellRequest = nil
			a.systemSay("Spell confirmation dismissed; nothing was spent.")
		default:
			request := *a.spellRequest
			a.turnBusy = true
			return func() tea.Msg {
				result, err := se.ConfirmAction(ctx, campaign, request)
				return spellConfirmedMsg{result, err}
			}
		}
		return nil
	}
	if len(args) == 0 {
		a.systemSay(spellUsage)
		return nil
	}
	entry, slot, picks := args[0], 0, []int{}
	var protected []int
	prayerDice := map[int]int{}
	heighten := 0
	bareOptions := strings.ReplaceAll(entry, "+free-", "+")
	pair := strings.HasSuffix(bareOptions, "+careful-spell+heightened-spell")
	heightened := 0
	var sculpt []int
	overchannel, borrowed, quick := false, false, false
	var into uuid.UUID
	for _, arg := range args[1:] {
		if value, storing := strings.CutPrefix(arg, "into="); storing && into == uuid.Nil {
			var err error
			if into, err = uuid.Parse(value); err != nil {
				a.systemSay(spellUsage)
				return nil
			}
			continue
		}
		if arg == fromCompanion && !borrowed {
			borrowed = true
			continue
		}
		if arg == withFastHands && !quick {
			quick = true
			continue
		}
		if arg == srd521.OverchannelOption && !overchannel {
			overchannel = true
			continue
		}
		if value, choosing := strings.CutPrefix(arg, "sculpt="); choosing && sculpt == nil {
			var ok bool
			if sculpt, ok = numbered(value); !ok {
				a.systemSay(spellUsage)
				return nil
			}
			continue
		}
		if value, choosing := strings.CutPrefix(arg, "heighten="); choosing {
			n, err := strconv.Atoi(value)
			if !strings.HasSuffix(bareOptions, "+heightened-spell") || heighten != 0 || heightened != 0 || err != nil || n < 1 {
				a.systemSay(spellUsage)
				return nil
			}
			if pair {
				heighten = n
			} else {
				heightened = n
			}
			continue
		}
		if value, choosing := strings.CutPrefix(arg, "protect="); choosing {
			if len(protected) > 0 || (!pair && !strings.HasSuffix(bareOptions, "+careful-spell")) {
				a.systemSay(spellUsage)
				return nil
			}
			var ok bool
			if protected, ok = numbered(value); !ok {
				a.systemSay(spellUsage)
				return nil
			}
			continue
		}

		value, isSlot := strings.CutPrefix(arg, "slot=")
		if !isSlot && entry == srd521.PrayerOfHealingSpell {
			if index, raw, chosen := strings.Cut(value, ":"); chosen {
				n, nErr := strconv.Atoi(index)
				d, dErr := strconv.Atoi(raw)
				if nErr != nil || dErr != nil || n < 1 || d < 1 || d > 20 || slices.Contains(picks, n) {
					a.systemSay("Use target:dice for a positive Hit Dice choice, for example 2:1.")
					return nil
				}
				prayerDice[n] = d
				picks = append(picks, n)
				continue
			}
		}
		number, err := strconv.Atoi(value)
		if err != nil || number < 1 || (isSlot && (slot != 0 || number > 9)) || (!isSlot && !strings.HasPrefix(entry, "wand:") && slices.Contains(picks, number)) {
			a.systemSay(spellUsage)
			return nil
		}
		if isSlot {
			slot = number
		} else {
			picks = append(picks, number)
		}
	}
	if a.spellRequest != nil {
		a.systemSay("Confirm/retry or cancel the pending spell first.")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		preview, err := se.PreviewSpellCohort(ctx, campaign, entry, slot)
		if err == nil && preview != nil && into != uuid.Nil {
			preview, err = previewStoring(ctx, a.engine, campaign, preview, entry, slot, into)
			return spellPreparedMsg{preview: preview, picks: picks, err: err}
		}
		if err == nil && preview != nil && (overchannel || sculpt != nil) {
			preview, err = se.PreviewSpellCohort(ctx, campaign, evokerEntry(entry, preview, sculpt, overchannel), slot)
		}
		if err == nil && preview != nil && len(protected) > 0 {
			choices := preview.CarefulRecipients
			if choices == nil || len(protected) > choices.Limit || (pair && (heighten < 1 || heighten > len(choices.Targets))) {
				return spellPreparedMsg{preview: preview}
			}
			ids := []string{}
			for _, n := range protected {
				if n > len(choices.Targets) {
					return spellPreparedMsg{preview: preview}
				}
				ids = append(ids, choices.Targets[n-1].ID.String())
			}
			selected := entry + "=" + strings.Join(ids, ",")
			if pair {
				suffix := "+heightened-spell"
				if strings.HasSuffix(entry, "+free-heightened-spell") {
					suffix = "+free-heightened-spell"
				}
				selected = strings.TrimSuffix(entry, suffix) + "=" + strings.Join(ids, ",") + suffix + "=" + choices.Targets[heighten-1].ID.String()
			}
			preview, err = se.PreviewSpellCohort(ctx, campaign, selected, slot)
		}

		if err == nil && preview != nil && heightened > 0 {
			if h := preview.HeightenedRecipients; h != nil && heightened <= len(h.Targets) {
				preview, err = se.PreviewSpellCohort(ctx, campaign, entry+"="+h.Targets[heightened-1].ID.String(), slot)
			} else if preview.Reason == game.HeightenedHoldTargetReason && heightened <= len(preview.Targets) {
				preview, err = se.PreviewSpellCohort(ctx, campaign, entry+"="+preview.Targets[heightened-1].ID.String(), slot)
			}
		}
		if err == nil && preview != nil && quick {
			preview, err = previewQuick(ctx, a.engine, campaign, preview)
		}
		if err == nil && preview != nil && borrowed {
			preview, err = previewBorrowed(ctx, a.engine, campaign, preview)
		}
		return spellPreparedMsg{preview: preview, picks: picks, prayerDice: prayerDice, err: err}
	}
}

// previewBorrowed previews the same casting from the space of the linked companion.
func previewBorrowed(ctx context.Context, source any, campaign uuid.UUID, own *game.ActionPreview) (*game.ActionPreview, error) {
	se, ok := source.(fightEngine)
	i := slices.IndexFunc(own.Origins, func(o game.CastOrigin) bool { return o.ID != uuid.Nil })
	if !ok || i < 0 {
		return &game.ActionPreview{Intent: own.Intent, Reason: "You can't cast this from a companion's space now. /feature lists Gaze of Two Minds when you can link to one."}, nil
	}
	intent := own.Intent
	intent.CastFrom = own.Origins[i].ID
	return se.PreviewFight(ctx, campaign, intent)
}

// previewStoring previews casting a spell into an item that stores spells.
func previewStoring(ctx context.Context, source any, campaign uuid.UUID, own *game.ActionPreview, entry string, slot int, into uuid.UUID) (*game.ActionPreview, error) {
	se, ok := source.(fightEngine)
	if !ok {
		return own, nil
	}
	return se.PreviewFight(ctx, campaign, game.ActionIntent{ActorID: own.Intent.ActorID, Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot, Into: into})
}

// borrowedLine says that a spell can also be cast from a companion's space.
func borrowedLine(preview *game.ActionPreview) []string {
	if preview.Intent.CastFrom != uuid.Nil {
		return nil
	}
	for _, o := range preview.Origins {
		if o.ID != uuid.Nil && o.UnavailableReason == "" {
			return []string{"Add " + fromCompanion + " to cast it from " + o.Label + "."}
		}
	}
	return nil
}

// numbered reads a list of different line numbers such as "1,2".
func numbered(value string) (out []int, ok bool) {
	for _, raw := range strings.Split(value, ",") {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || slices.Contains(out, n) {
			return nil, false
		}
		out = append(out, n)
	}
	return out, true
}

// evokerEntry adds the Evoker's options to a cast entry. A number the preview
// didn't list leaves Sculpt Spells without creatures, and the server says what
// it needs.
func evokerEntry(entry string, preview *game.ActionPreview, sculpt []int, overchannel bool) string {
	if sculpt != nil {
		entry += "+" + srd521.SculptOption
		var ids []string
		if preview.Evoker != nil && preview.Evoker.Sculpt != nil {
			for _, n := range sculpt {
				if targets := preview.Evoker.Sculpt.Targets; n <= len(targets) {
					ids = append(ids, targets[n-1].ID.String())
				}
			}
		}
		if len(ids) == len(sculpt) {
			entry += "=" + strings.Join(ids, ",")
		}
	}
	if overchannel {
		entry += "+" + srd521.OverchannelOption
	}
	return entry
}

// evokerLines say what an Evoker can still add to a previewed cast.
func evokerLines(preview *game.ActionPreview) []string {
	if preview.Evoker == nil {
		return nil
	}
	var lines []string
	if roster := preview.Evoker.Sculpt; roster != nil {
		lines = append(lines, fmt.Sprintf("Sculpt Spells: protect up to %d of these with sculpt=1,2:", roster.Limit))
		for i, target := range roster.Targets {
			lines = append(lines, fmt.Sprintf("  %d. %s", i+1, target.Label))
		}
	}
	if preview.Evoker.Overchannel != "" {
		lines = append(lines, "Add overchannel to use it. "+preview.Evoker.Overchannel)
	}
	return lines
}

func (a *App) spellPrepared(msg spellPreparedMsg) {
	if msg.err != nil || msg.preview == nil {
		a.systemSay("That spell is unavailable for this campaign.")
		return
	}
	preview := msg.preview
	if roster := preview.CarefulRecipients; roster != nil && len(roster.Targets) > 0 {
		lines := []string{fmt.Sprintf("Careful Spell: protect up to %d visible creatures with protect=1,2.", roster.Limit)}
		if strings.HasSuffix(strings.ReplaceAll(preview.Intent.EntryID, "+free-", "+"), "+careful-spell+heightened-spell") {
			lines = append(lines, "Choose one visible creature for Heightened Spell with heighten=N.")
		}
		for i, target := range roster.Targets {
			lines = append(lines, fmt.Sprintf("%d. %s", i+1, target.Label))
		}
		a.systemSay(strings.Join(lines, "\n") + "\nNothing spent.")
		return
	}

	if roster := preview.HeightenedRecipients; roster != nil && len(roster.Targets) > 0 {
		lines := []string{"Heightened Spell: choose one visible creature with heighten=1."}
		for i, target := range roster.Targets {
			lines = append(lines, fmt.Sprintf("%d. %s", i+1, target.Label))
		}
		a.systemSay(strings.Join(lines, "\n") + "\nNothing spent.")
		return
	}
	if !preview.Available {
		if preview.Reason == game.HeightenedHoldTargetReason && len(preview.Targets) > 0 {
			lines := []string{"Choose one offered creature with heighten=1, then list the numbered targets after slot=."}
			for i, target := range preview.Targets {
				lines = append(lines, fmt.Sprintf("%d. %s", i+1, target.Label))
			}
			a.systemSay(strings.Join(lines, "\n") + "\nNothing spent.")
			return
		}
		// A scroll that can't be read still says what it holds.
		if preview.Intent.Kind == srd521.ItemUse && len(preview.Options) > 0 {
			a.systemSay(preview.Reason + "\n" + strings.Join(preview.Options, " "))
			return
		}
		lines := []string{preview.Reason}
		if srd521.EvokerEntry(preview.Intent.EntryID).Sculpting {
			lines = append(lines, evokerLines(preview)...)
		}
		a.systemSay(strings.Join(append(lines, borrowedLine(preview)...), "\n"))
		return
	}
	if preview.Intent.Kind == combat.EncounterRollChoice && len(preview.Targets) == 0 {
		a.spellRequest = &engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
		a.systemSay("Preview only: " + strings.Join(preview.Options, " ") + ". /confirm-spell to commit; /cancel-spell to dismiss.")
		return
	}
	limit := max(1, preview.MaxTargets)
	if len(msg.picks) == 0 {
		lines := []string{fmt.Sprintf("Known targets (choose up to %d):", limit)}
		if preview.Intent.ItemID != uuid.Nil && len(preview.Options) > 0 {
			lines = append([]string{preview.Options[0]}, lines...)
		}
		if preview.Intent.EntryID == srd521.PrayerOfHealingSpell {
			lines = append(lines, "Optionally use target:dice to spend that many of the target's Hit Dice, for example 2:1.")
		}
		for i, target := range preview.Targets {
			label := target.Label
			if target.PrayerHitDice > 0 {
				label += fmt.Sprintf(" (%d Hit Dice available)", target.PrayerHitDice)
			}
			lines = append(lines, fmt.Sprintf("%d. %s", i+1, label))
		}
		lines = append(append(lines, evokerLines(preview)...), borrowedLine(preview)...)
		a.systemSay(strings.Join(lines, "\n") + "\nNothing spent. " + spellUsage)
		return
	}
	if strings.Contains(preview.Intent.EntryID, ":missiles-") && len(msg.picks) != 1 && len(msg.picks) != limit {
		a.systemSay("Choose one target for all darts or one target per dart.")
		return
	}
	if len(msg.picks) > limit {
		a.systemSay(fmt.Sprintf("This spell takes up to %d targets.", limit))
		return
	}
	request := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
	names := make([]string, 0, len(msg.picks))
	for _, number := range msg.picks {
		if number > len(preview.Targets) {
			a.systemSay("That target number is not offered; list them again.")
			return
		}
		target := preview.Targets[number-1]
		if preview.MaxTargets > 1 {
			request.TargetIDs = append(request.TargetIDs, target.ID)
		} else {
			request.TargetID = target.ID
		}
		label := target.Label
		if count := msg.prayerDice[number]; count > 0 {
			if count > target.PrayerHitDice {
				a.systemSay("That recipient cannot spend that many Hit Dice.")
				return
			}
			if request.PrayerHitDice == nil {
				request.PrayerHitDice = map[uuid.UUID]int{}
			}
			request.PrayerHitDice[target.ID] = count
			label += fmt.Sprintf(" (up to %d Hit Dice)", count)
		}
		names = append(names, label)
	}
	a.spellRequest = &request
	a.systemSay("Preview only: " + strings.Join(preview.Options, " ") + " Targets: " + strings.Join(names, ", ") + ". /confirm-spell to commit; /cancel-spell to dismiss.")
}
