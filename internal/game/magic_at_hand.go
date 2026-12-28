package game

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// MagicAtHand is one of a character's magic items that is within its reach.
type MagicAtHand struct {
	ID         uuid.UUID
	Name       string
	Quantity   int
	Equipped   bool
	Properties []byte
	Item       srd521.MagicItem
}

// ReadMagicAtHand reads a character's magic items of the families that it has at hand:
// not packed in a container and not loaded on an animal or a vehicle.
func ReadMagicAtHand(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool, families ...string) ([]MagicAtHand, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,name,quantity,equipped,properties FROM items
 WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND (split_part(split_part(properties->>'srd521_item','/items/',2),'/',1)=ANY($3::text[]) OR properties->>'srd521_id'=ANY($3::text[])) ORDER BY id`+locking, db.ToPgUUID(campaign), db.ToPgUUID(actor), families)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (MagicAtHand, error) {
		var m MagicAtHand
		return m, row.Scan(&m.ID, &m.Name, &m.Quantity, &m.Equipped, &m.Properties)
	})
	if err != nil || len(all) == 0 {
		return nil, err
	}
	loaded, err := ReadTransports(ctx, database, campaign, lock)
	if err != nil {
		return nil, err
	}
	gear, err := readGear(ctx, database, campaign, actor, lock)
	if err != nil {
		return nil, err
	}
	var out []MagicAtHand
	for _, m := range all {
		item, magic := srd521.ReadMagicItem(m.Properties)
		if !magic || carrierOf(loaded, m.ID) != nil {
			continue
		}
		packed, err := packedOwner(gear, m.ID)
		if err != nil {
			return nil, err
		}
		if packed == uuid.Nil {
			m.Item = item
			out = append(out, m)
		}
	}
	return out, nil
}

// warningWeapon is the Weapon of Warning that the character is attuned to and has
// within reach, or nil.
func warningWeapon(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, lock bool) (*MagicAtHand, error) {
	items, err := ReadMagicAtHand(ctx, database, campaign, actor, lock, srd521.WeaponOfWarningID)
	for i := range items {
		if items[i].Item.Attuned {
			return &items[i], err
		}
	}
	return nil, err
}
