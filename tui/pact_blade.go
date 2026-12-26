package tui

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const pactBladeUsage = "Use /as ACTOR-UUID /pact-blade WEAPON-SLUG to conjure a weapon, /as ACTOR-UUID /pact-blade ITEM-ID to bond with a magic weapon you carry, or /as ACTOR-UUID /pact-blade dismiss."

type pactBladeReader interface {
	PreviewPactBlade(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
}

func (a *App) previewPactBlade(ctx context.Context, campaign uuid.UUID, fields []string) tea.Cmd {
	actor, named := engine.ActorFromContext(ctx)
	if !named || actor == uuid.Nil || len(fields) != 2 {
		a.systemSay(pactBladeUsage)
		return nil
	}
	entry := fields[1]
	if entry == "dismiss" {
		entry = srd521.PactBladeEnd
	} else if item, err := uuid.Parse(entry); err == nil && item != uuid.Nil {
		entry = srd521.PactTouchEntry(item)
	} else if !srd521.PactWeaponOption(entry) {
		a.systemSay(pactBladeUsage)
		return nil
	}
	reader, ok := a.engine.(pactBladeReader)
	if !ok {
		a.systemSay("Pact of the Blade is unavailable.")
		return nil
	}
	intent := game.ActionIntent{ActorID: actor, Kind: srd521.FeaturePactOfTheBlade, EntryID: entry}
	a.turnBusy = true
	return func() tea.Msg {
		p, err := reader.PreviewPactBlade(ctx, campaign, entry)
		// Do not display unproven actor-specific state or native diagnostics.
		if err != nil || p == nil || !p.Available || p.Intent != intent ||
			p.ExpectedRevision == "" || len(p.Targets) != 0 {
			return packPreparedMsg{campaign: campaign}
		}
		return packPreparedMsg{campaign: campaign, p: p}
	}
}
