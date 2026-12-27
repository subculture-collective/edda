package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// regenerate pays every worn item that gives Hit Points as time passes for the
// campaign time since it was last paid: the confirmed action's own, and what the
// storyteller passed before it. The second paid up to is saved on the item. One
// that is off, or merged into a Wild Shape form, forgets it, so time it did
// nothing for is never paid.
func regenerate(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) ([]*srd521.Regeneration, error) {
	rows, err := tx.Query(ctx, `SELECT i.id,c.id,(i.properties->>'`+srd521.ItemRegeneratedKey+`')::bigint,c.name,c.hp,c.max_hp,c.stats FROM items i JOIN player_characters c ON c.id=i.player_character_id WHERE i.campaign_id=$1 AND i.quantity=1 AND (i.properties->>'srd521_id'=$2 OR i.properties->>'srd521_item'=ANY($3)) ORDER BY i.id FOR UPDATE`,
		campaign, srd521.RingOfRegenerationID, srd521.RegeneratorItems())
	if err != nil {
		return nil, err
	}
	type owned struct {
		ID, Owner uuid.UUID
		Since     *int
		Name      string
		HP, MaxHP int
		Stats     []byte
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[owned])
	if err != nil || len(items) == 0 {
		return nil, err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	var receipts []*srd521.Regeneration
	for i, item := range items {
		var paid *int
		if gives, on := srd521.Regenerators(item.Stats, now)[item.ID.String()]; on {
			paid = &now
			if item.Since != nil {
				at, healed, err := gives.Pay(*item.Since, now, item.HP, item.MaxHP, srd521.IsRotting(item.Stats) || encounter.HealingBlocked(item.Owner), dice)
				if err != nil {
					return nil, err
				}
				paid = &at
				if healed != nil {
					healed.Name = item.Name
					if err := guarded(ctx, tx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND hp=$4`, healed.HPAfter, item.Owner, campaign, item.HP); err != nil {
						return nil, err
					}
					if encounter != nil {
						encounter.SetHP(item.Owner, healed.HPAfter)
					}
					// Its wearer's next item starts from there.
					for j := range items[i+1:] {
						if other := &items[i+1+j]; other.Owner == item.Owner {
							other.HP = healed.HPAfter
						}
					}
					receipts = append(receipts, healed)
				}
			}
		}
		if paid == nil && item.Since == nil || paid != nil && item.Since != nil && *paid == *item.Since {
			continue
		}
		if err := guarded(ctx, tx, `UPDATE items SET properties=CASE WHEN $1::bigint IS NULL THEN properties-'`+srd521.ItemRegeneratedKey+`' ELSE properties||jsonb_build_object('`+srd521.ItemRegeneratedKey+`',$1::bigint) END,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, paid, item.ID, campaign); err != nil {
			return nil, err
		}
	}
	return receipts, nil
}
