package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PreviewFight prepares the acting character's next step in a fight for the
// trusted terminal: rolling Initiative (combat.EncounterStart) or a turn move.
// An empty weapon starts the fight without one, or with the first equipped
// weapon that can start it when the character needs a weapon to do so.
func (e *Engine) PreviewFight(ctx context.Context, campaignID uuid.UUID, kind, weapon string) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	intent := game.ActionIntent{ActorID: pc.ID, Kind: kind, EntryID: weapon}
	p, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	if p.Preview.Available || kind != combat.EncounterStart || weapon != "" {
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
