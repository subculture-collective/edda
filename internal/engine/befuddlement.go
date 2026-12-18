package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func saveBefuddlement(ctx context.Context, tx pgx.Tx, campaign, caster, target, cast uuid.UUID, e *combat.Encounter) error {
	if e == nil || e.Multi() || !e.IsFoe(target) || !game.BefuddlementRoster(e.RosterOf(target)) || caster == uuid.Nil || target == caster || cast == uuid.Nil {
		return ErrActionRefresh
	}
	effect, err := json.Marshal(game.BefuddlementEffect{Profile: game.BefuddlementProfile, CastID: cast, CasterID: caster, TargetID: target})
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+game.BefuddlementKey+`}', $1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, effect, target, campaign)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	for i := range e.Actors {
		if e.Actors[i].ID == target {
			e.Actors[i].BefuddlementCast = cast.String()
		}
	}
	return nil
}
