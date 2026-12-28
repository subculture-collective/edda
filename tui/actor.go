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
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

// Action commands act as the current (newest) character. "/as <name>" in front
// of one acts as another for that command only.

type actorEngine interface {
	FindActor(context.Context, uuid.UUID, string) (engine.Actor, error)
}

// actorFoundMsg answers "/as <name> <command>". name is what the player typed.
type actorFoundMsg struct {
	actor         engine.Actor
	name, command string
	err           error
}

const actorUsage = "Action commands act as your current (newest) character. Put /as and a name or ID in front of one to act as another, such as /as Mira /fall. Confirm and cancel commands keep the previewed character, and /faith and /end-concentration name their own caster, so they take no /as."

// actorCommands are the commands that act as a chosen character. Those mapped
// to true take no arguments: with any, the text is no longer the command.
var actorCommands = map[string]bool{
	"/swim-hour":          true,
	"/extinguish-burning": true,
	"/spirit-guardians":   false, "/guardians": false,
	"/acid-arrow": false, "/bless": false, "/counterspell": false, "/death-save": false, "/spell": false,
	"/detect-magic": false, "/study-detect-magic": false, "/door": false, "/travel": false, "/gm": false, "/stand": false, "/drop-prone": false, "/crawl": false, "/step": false, "/jump": false, "/mount": false, "/rest": false,
	"/saving-throw": false, "/fall": false, "/light": false, "/cover-light": false, "/uncover-light": false, "/dismiss-light": false,
	"/don": false, "/doff": false, "/hold": false, "/stow": false, "/attune": false, "/unattune": false, "/drink": false,
	"/unpack": false, "/item": false, "/ally-aid": false, "/first-aid": false, "/purchased-healers-kit": false, "/drink-greater-potion": false,
	"/berry-eat":  false,
	"/pact-blade": false,
	"/backpack":   false,
	"/utilize":    false,
	"/coins":      false, "/pay": false, "/lifestyle": false, "/provision": false, "/buy": false, "/sell": false, "/copy-spell": false,
	"/mounts": false, "/load": false, "/hitch": false, "/repair": false,
	"/craft": false, "/make": false, "/workday": false,
	"/choices": true, "/choose": false,
	"/feature": false, "/gear": false, "/answer": false,
	"/fight": false, "/champion-initiative": true, "/unarmed": false, "/champion-unarmed": false, "/champion-end-turn": true, "/heroic-warrior": true, "/action-surge": true, "/easy-athletics": true, "/tactical-mind": true, "/decline-tactical-mind": true,
}

// parseActorCommand splits "/as <name> <command>". The name runs to the first
// word that starts with "/", so it may hold spaces.
func parseActorCommand(words []string) (name, command string) {
	i := slices.IndexFunc(words, func(word string) bool { return strings.HasPrefix(word, "/") })
	if i < 0 {
		return strings.Join(words, " "), ""
	}
	return strings.Join(words[:i], " "), strings.Join(words[i:], " ")
}

// updateActor handles the /as prefix: it finds the named character, then runs
// the command as that character. It reports whether the message belonged to it.
func (a App) updateActor(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case actorInventoryMsg:
		a.showNamedInventory(msg)
		return a, nil, true
	case actorFoundMsg:
		a.turnBusy = false
		if msg.err != nil {
			var refused engine.ActorError
			if errors.As(msg.err, &refused) {
				a.systemSay(refused.Reason)
				return a, nil, true
			}
			a.logActionError("character choice failed", msg.err)
			a.systemSay("Choosing a character is unavailable.")
			return a, nil, true
		}
		if cmd, _, _ := strings.Cut(msg.command, " "); cmd == "/purchased-healers-kit" && msg.actor.ID.String() != msg.name {
			a.systemSay("That exact active character is unavailable.")
			return a, nil, true
		}
		if cmd, _, _ := strings.Cut(msg.command, " "); (cmd == "/drink-greater-potion" || cmd == "/berry-eat" || cmd == "/pact-blade") && msg.actor.ID.String() != msg.name {
			a.systemSay("That exact active character is unavailable.")
			return a, nil, true
		}
		if cmd, _, _ := strings.Cut(msg.command, " "); cmd == "/backpack" && msg.actor.ID.String() != msg.name {
			a.systemSay("That exact active character is unavailable.")
			return a, nil, true
		}
		// A list's follow-up hint, such as "/light red 2", leaves /as out.
		a.systemSay(fmt.Sprintf("Acting as %s for this command only. Start a follow-up preview with /as %s too.", msg.actor.Name, msg.name))
		// The preview commands capture this context, so only this command acts
		// as the chosen character.
		scoped := a
		scoped.ctx = engine.WithActor(a.ctx, msg.actor.ID)
		model, cmd := scoped.update(narrative.SubmitMsg{Input: msg.command})
		if next, ok := model.(App); ok {
			next.ctx = a.ctx
			model = next
		}
		return model, cmd, true
	case narrative.SubmitMsg:
		fields := strings.Fields(msg.Input)
		if len(fields) > 0 && strings.EqualFold(fields[0], "/inventory") {
			a.systemSay(namedInventoryUsage)
			return a, nil, true
		}
		if len(fields) == 0 || fields[0] != "/as" {
			return a, nil, false
		}
		if a.turnBusy {
			return a, nil, true
		}
		name, command := parseActorCommand(fields[1:])
		if word, _, _ := strings.Cut(command, " "); strings.EqualFold(word, "/inventory") {
			cmd := a.readNamedInventory(name, command)
			return a, cmd, true
		}
		se, ok := a.engine.(actorEngine)
		if !ok {
			a.systemSay("Choosing a character is unavailable.")
			return a, nil, true
		}
		if command != "" {
			words := strings.Fields(command)
			if len(words) >= 2 && words[0] == "/gm" && words[1] == "magic-item-policy" {
				a.systemSay(magicPolicyStatusHelp)
				return a, nil, true
			}
			if words[0] == "/backpack" {
				id, err := uuid.Parse(name)
				if err != nil || id == uuid.Nil || id.String() != name {
					a.systemSay(namedBackpackUsage)
					return a, nil, true
				}
			}
			if words[0] == "/pact-blade" {
				id, err := uuid.Parse(name)
				if err != nil || id == uuid.Nil || id.String() != name {
					a.systemSay(pactBladeUsage)
					return a, nil, true
				}
			}
			noArguments, known := actorCommands[words[0]]
			if words[0] == "/drink-greater-potion" || words[0] == "/berry-eat" {
				id, err := uuid.Parse(name)
				if err != nil || id == uuid.Nil || id.String() != name {
					if words[0] == "/berry-eat" {
						a.systemSay("Use /as ACTOR-UUID /berry-eat BERRY-ID.")
					} else {
						a.systemSay("Use /as ACTOR-UUID /drink-greater-potion ITEM-ID.")
					}
					return a, nil, true
				}
			}

			if words[0] == "/purchased-healers-kit" {
				id, err := uuid.Parse(name)
				if err != nil || id == uuid.Nil || id.String() != name {
					a.systemSay("Use /as ACTOR-UUID /purchased-healers-kit KIT-ID ALLY-ID.")
					return a, nil, true
				}
			}

			if !known || (noArguments && len(words) > 1) || name == "" {
				a.systemSay(actorUsage)
				return a, nil, true
			}
		} else {
			// With no command, list the characters.
			a.systemSay(actorUsage)
			name = ""
		}
		a.turnBusy = true
		ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
		return a, func() tea.Msg {
			actor, err := se.FindActor(ctx, campaign, name)
			return actorFoundMsg{actor, name, command, err}
		}, true
	}
	return a, nil, false
}
