package engine

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PreviewFight prepares the acting character's next step in a fight for the
// trusted terminal: rolling Initiative (combat.EncounterStart) or a turn move.
// An empty weapon starts the fight without one, or with the first equipped
// weapon that can start it when the character needs a weapon to do so. For the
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
	p, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	if intent.Kind == combat.EncounterReact {
		// The reaction answers one creature.
		p.Preview.Targets = slices.DeleteFunc(slices.Clone(p.Preview.Targets), func(t game.ActionTarget) bool { return t.ID != trigger.TargetID })
	}
	if p.Preview.Available || intent.Kind != combat.EncounterStart || intent.EntryID != "" {
		return p.Preview, nil
	}
	rows, err := e.baseDB.Query(ctx, `SELECT id::text FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND item_type='weapon' AND equipped AND quantity>0 ORDER BY name,id`, db.ToPgUUID(campaignID), db.ToPgUUID(pc.ID))
	if err != nil {
		return nil, err
	}
	weapons, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	for _, id := range weapons {
		intent.EntryID = id
		armed, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
		if err != nil {
			return nil, err
		}
		if armed.Preview.Available {
			return armed.Preview, nil
		}
	}
	return p.Preview, nil
}
