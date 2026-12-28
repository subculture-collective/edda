package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

const featureUsage = "Use /feature to list what your class features can do, then /feature NUMBER to prepare one. " +
	"When it asks for creatures, add their numbers: /feature NUMBER 1 2. Preserve Life takes shares: /feature NUMBER 1=10 2=5. " +
	"For another option of an action, add option=NUMBER. Then /confirm-feature or /cancel-feature."

const gearUsage = "Use /gear to list what you can do with your gear, then /gear NUMBER to prepare one. " +
	"When it asks for a target, add its number: /gear NUMBER 1. Then /confirm-gear or /cancel-gear."

type featureEngine interface {
	fightEngine
	ClassActions(context.Context, uuid.UUID) ([]srd521.ClassAction, error)
	GearActions(context.Context, uuid.UUID) ([]srd521.ClassAction, error)
}

// sheetList is one numbered list of actions on the sheet, and the command that runs them.
type sheetList struct {
	command, usage string
	// title heads the list; empty and unread say that there is none.
	title, empty, unread string
	read                 func(featureEngine, context.Context, uuid.UUID) ([]srd521.ClassAction, error)
}

var sheetLists = map[string]sheetList{
	"/feature": {command: "feature", usage: featureUsage, title: "What your class features can do:",
		empty:  "Your class features have no actions of their own. Spells are under /spell, rests under /rest and attacks under /weapon-attack and /fight.",
		unread: "Could not read your class features.", read: featureEngine.ClassActions},
	"/gear": {command: "gear", usage: gearUsage, title: "What you can do with your gear:",
		empty:  "Nothing you carry has an action of its own here. Weapons are under /weapon-attack, lamps and torches under /utilize and magic items under /item.",
		unread: "Could not read your gear.", read: featureEngine.GearActions},
}

// featureAsk is what the player typed after /feature: a number of the list, 0
// for the list itself, and the numbers of what its preview offers.
type featureAsk struct {
	action, option int
	targets        []int
	// shares holds each target's Hit Points of a shared pool.
	shares []int
}

func parseFeature(words []string) (ask featureAsk, ok bool) {
	number := func(word string) int {
		n, err := strconv.Atoi(word)
		if err != nil || n < 1 {
			ok = false
		}
		return n
	}
	ok = true
	for i, word := range words {
		target, share, shared := strings.Cut(word, "=")
		switch {
		case i == 0:
			ask.action = number(word)
		case shared && target == "option":
			ask.option = number(share)
		case shared:
			ask.targets, ask.shares = append(ask.targets, number(target)), append(ask.shares, number(share))
		default:
			ask.targets = append(ask.targets, number(word))
		}
	}
	// Either every creature has a share or none has.
	return ask, ok && (len(ask.shares) == 0 || len(ask.shares) == len(ask.targets))
}

// entry is the entry ID that names the option or the shares asked for, or ""
// when the action's own entry already says it all. A number the preview does
// not offer is refused.
func (ask featureAsk) entry(p *game.ActionPreview) (entry string, ok bool) {
	switch {
	case ask.option > len(p.Choices) || len(ask.shares) > 0 && p.SharePool == 0:
		return "", false
	case ask.option > 0:
		return p.Choices[ask.option-1].EntryID, true
	case len(ask.shares) == 0:
		return "", true
	}
	parts := make([]string, len(ask.shares))
	for i, share := range ask.shares {
		if ask.targets[i] > len(p.Targets) {
			return "", false
		}
		parts[i] = fmt.Sprintf("%s=%d", p.Targets[ask.targets[i]-1].ID, share)
	}
	return p.Intent.EntryID + ":" + strings.Join(parts, ","), true
}

type featurePreparedMsg struct {
	campaign uuid.UUID
	list     sheetList
	actions  []srd521.ClassAction
	ask      featureAsk
	// p is the preview of the action asked for; nil for the list. refused says
	// that it doesn't offer a number the player gave.
	p       *game.ActionPreview
	refused bool
	err     error
}

// previewListed reads "/feature ..." or "/gear ..." and lists the actions or previews the one
// it names.
func (a *App) previewListed(ctx context.Context, campaign uuid.UUID, words []string) tea.Cmd {
	list := sheetLists[words[0]]
	se, supported := a.engine.(featureEngine)
	ask, ok := parseFeature(words[1:])
	if !supported || !ok {
		a.systemSay(list.usage)
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		m := featurePreparedMsg{campaign: campaign, list: list, ask: ask}
		if m.actions, m.err = list.read(se, ctx, campaign); m.err != nil || ask.action == 0 || ask.action > len(m.actions) {
			return m
		}
		action := m.actions[ask.action-1]
		intent := game.ActionIntent{Kind: action.Kind, EntryID: action.EntryID, SlotLevel: action.SlotLevel}
		if m.p, m.err = se.PreviewFight(ctx, campaign, intent); m.err != nil || m.p == nil {
			return m
		}
		entry, ok := ask.entry(m.p)
		if m.refused = !ok; ok && entry != "" {
			intent.EntryID = entry
			m.p, m.err = se.PreviewFight(ctx, campaign, intent)
		}
		return m
	}
}

// offered numbers what a preview lists, for the player to name.
func offered[T any](items []T, label func(T) string) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = fmt.Sprintf("%d. %s", i+1, label(item))
	}
	return strings.Join(parts, "; ")
}

func featureTarget(t game.ActionTarget) string {
	label := t.Label
	if t.DistanceFeet != nil {
		label += fmt.Sprintf(" (%d feet)", *t.DistanceFeet)
	}
	if t.UnavailableReason != "" {
		label += ", not possible: " + strings.TrimSuffix(t.UnavailableReason, ".")
	}
	return label
}

// featurePrepared shows the list, asks for what an action still needs, or
// holds it for /confirm-feature.
func (a *App) featurePrepared(m featurePreparedMsg) {
	a.turnBusy = false
	if m.err == nil && m.p != nil {
		defer a.sceneAsked(m.p)
	}
	switch {
	case m.err != nil || m.p == nil && m.ask.action > 0 && m.ask.action <= len(m.actions):
		a.systemSay(m.list.unread)
		return
	case len(m.actions) == 0:
		a.systemSay(m.list.empty)
		return
	case m.p == nil:
		lines := make([]string, len(m.actions))
		for i, action := range m.actions {
			lines[i] = fmt.Sprintf("%d. %s", i+1, action.Label)
		}
		a.systemSay(fmt.Sprintf("%s\n%s\nRun /%s NUMBER to prepare one.", m.list.title, strings.Join(lines, "\n"), m.list.command))
		return
	}
	p, name := m.p, m.actions[m.ask.action-1].Label
	command := fmt.Sprintf("/%s %d", m.list.command, m.ask.action)
	if m.ask.option > 0 {
		command += fmt.Sprintf(" option=%d", m.ask.option)
	}
	targets := offered(p.Targets, featureTarget)
	switch {
	case p.SharePool > 0 && (m.refused || len(m.ask.shares) == 0):
		a.systemSay(fmt.Sprintf("%s\nShare up to %d Hit Points among: %s. Run %s 1=POINTS 2=POINTS.", name, p.SharePool, targets, command))
		return
	case !p.Available:
		a.systemSay(p.Reason)
		return
	case m.refused:
		a.systemSay("That number isn't offered. " + m.list.usage)
		return
	}
	request := &packRequest{engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}, m.campaign, m.list.command}
	var note string
	if p.TargetChoice != "" {
		most := max(p.MaxTargets, 1)
		picks := m.ask.targets
		if len(picks) == 0 && p.TargetChoice == game.TargetRequired && len(p.Targets) == 1 {
			picks = []int{1}
		}
		var ids []uuid.UUID
		var names []string
		for _, n := range picks {
			if n > len(p.Targets) || len(picks) > most {
				a.systemSay(fmt.Sprintf("Name up to %d of these: %s.", most, targets))
				return
			}
			if reason := p.Targets[n-1].UnavailableReason; reason != "" {
				a.systemSay(p.Targets[n-1].Label + ": " + reason)
				return
			}
			ids, names = append(ids, p.Targets[n-1].ID), append(names, p.Targets[n-1].Label)
		}
		switch {
		case len(ids) == 0 && p.TargetChoice == game.TargetRequired:
			options := ""
			if len(p.Choices) > 1 {
				options = "\nOptions: " + offered(p.Choices, func(c srd521.CreationChoice) string { return c.Label }) + ". Add option=NUMBER for another."
			}
			a.systemSay(fmt.Sprintf("%s\nName up to %d of these: %s. Run %s 1%s", name, most, targets, command, options))
			return
		case len(ids) == 0:
			note = fmt.Sprintf(" You can name up to %d of these: %s. Cancel this and run %s 1.", most, targets, command)
		case p.MaxTargets > 0:
			request.TargetIDs = ids
		default:
			request.TargetID = ids[0]
		}
		if len(names) > 0 {
			name += " (" + strings.Join(names, ", ") + ")"
		}
	}
	a.records.pack = request
	a.systemSay(name + ": " + strings.TrimSpace(strings.Join(p.Options, " ")+note) + fmt.Sprintf(" /confirm-%[1]s or /cancel-%[1]s", m.list.command))
}
