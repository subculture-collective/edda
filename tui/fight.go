package tui

import (
	"context"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
)

const fightUsage = "Use /fight to list creatures, /fight TARGET-ID [WEAPON-ID] to roll Initiative, or /fight approach|retreat|move|end-turn on your turn, or /fight react|decline when a creature gives you a reaction; then /confirm-fight or /cancel-fight."

type fightEngine interface {
	PreviewFight(context.Context, uuid.UUID, string, string) (*game.ActionPreview, error)
}

type fightPreparedMsg struct {
	campaign uuid.UUID
	target   uuid.UUID
	p        *game.ActionPreview
	err      error
}

// previewFight reads "/fight ..." and previews what it names.
func (a *App) previewFight(ctx context.Context, campaign uuid.UUID, fields []string) tea.Cmd {
	se, ok := a.engine.(fightEngine)
	kind, weapon, target := combat.EncounterStart, "", uuid.Nil
	valid := ok && len(fields) <= 3
	if valid && len(fields) > 1 && fields[1] == "react" {
		kind = combat.EncounterReact
		if len(fields) == 3 {
			weapon = fields[2]
			valid = uuid.Validate(weapon) == nil
		}
	} else if valid && len(fields) == 2 && guardiansMoves[fields[1]] != "" {
		kind = guardiansMoves[fields[1]]
	} else if valid && len(fields) > 1 {
		var err error
		target, err = uuid.Parse(fields[1])
		valid = err == nil && target != uuid.Nil
		if valid && len(fields) == 3 {
			weapon = fields[2]
			valid = uuid.Validate(weapon) == nil
		}
	}
	if !valid {
		a.systemSay(fightUsage)
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		p, err := se.PreviewFight(ctx, campaign, kind, weapon)
		return fightPreparedMsg{campaign, target, p, err}
	}
}

// fightPrepared lists the creatures a fight can start with, or holds the
// previewed step for /confirm-fight.
func (a *App) fightPrepared(m fightPreparedMsg) {
	a.turnBusy = false
	switch {
	case m.err != nil || m.p == nil:
		a.systemSay("Could not preview the fight.")
		return
	case !m.p.Available:
		a.systemSay(m.p.Reason)
		return
	}
	request := &packRequest{engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: m.p.ExpectedRevision, Intent: m.p.Intent}, m.campaign, "fight"}
	label := ""
	if m.p.Intent.Kind == combat.EncounterReact && len(m.p.Targets) == 1 {
		request.TargetID, label = m.p.Targets[0].ID, m.p.Targets[0].Label+": "
	}
	if m.p.Intent.Kind == combat.EncounterStart {
		var known []string
		for _, target := range m.p.Targets {
			if target.ID == m.target {
				if target.UnavailableReason != "" {
					a.systemSay(target.UnavailableReason)
					return
				}
				request.TargetID, label = target.ID, target.Label+": "
			}
			if target.UnavailableReason == "" {
				known = append(known, target.Label+" ("+target.ID.String()+")")
			}
		}
		switch {
		case m.target != uuid.Nil && request.TargetID == uuid.Nil:
			a.systemSay("That target is unavailable.")
			return
		case m.target == uuid.Nil && len(known) == 0:
			a.systemSay("No creature is ready to fight. The campaign owner can rule one with /gm foes.")
			return
		case m.target == uuid.Nil:
			a.systemSay("Creatures ready to fight: " + strings.Join(known, ", ") + ". Run /fight TARGET-ID to roll Initiative.")
			return
		}
	}
	a.records.pack = request
	a.systemSay(label + strings.Join(m.p.Options, " ") + " /confirm-fight or /cancel-fight")
}
