package engine

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

// PreviewFight prepares the acting character's next step in a fight for the
// trusted terminal: rolling Initiative (combat.EncounterStart) or a turn move.
// An empty weapon starts the fight as game.PreviewFightAction does. For the
// attack of a pending reaction it is the weapon offered with that reaction.
func (e *Engine) PreviewFight(ctx context.Context, campaignID uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	var trigger combat.ReactionTrigger
	if intent.Kind == combat.EncounterReact {
		encounter, err := game.ReadEncounter(ctx, e.baseDB, campaignID)
		if err != nil {
			return nil, err
		}
		if encounter != nil && encounter.Reaction != nil && encounter.Reaction.Pending != nil {
			trigger = *encounter.Reaction.Pending
		}
		if intent.EntryID == "" {
			intent.EntryID = trigger.WeaponID.String()
		}
	}
	intent.ActorID = pc.ID
	p, err := game.PreviewFightAction(ctx, e.baseDB, c, pc, intent)
	if err != nil {
		return nil, err
	}
	if intent.Kind == combat.EncounterReact {
		// The reaction answers one creature.
		p.Preview.Targets = slices.DeleteFunc(slices.Clone(p.Preview.Targets), func(t game.ActionTarget) bool { return t.ID != trigger.TargetID })
	}
	return p.Preview, nil
}

// WaitingChoice reads the choice that the acting character's last roll left
// open, or nil.
func (e *Engine) WaitingChoice(ctx context.Context, campaignID uuid.UUID) (*game.WaitingChoice, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return game.ReadWaitingChoice(ctx, e.baseDB, c, pc)
}
