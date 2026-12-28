package game

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The ordinary market grants one exact non-ammunition item per completed
// purchase. Daily intake accepts only the explicitly supported provisions.
func readPurchasedNutritionItems(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool, slug string) ([]NutritionRation, error) {
	if slug != "rations" && slug != "waterskin" {
		return nil, nil
	}
	identity := srd521.EquipmentIdentityForSlug(slug)
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	rows, err := db.Query(ctx, `SELECT id,name,quantity,properties-'`+srd521.ContainerLiquidKey+`' FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND item_type='misc' AND rarity='common' AND NOT equipped AND quantity=1 AND properties->>'srd521_item'=$3 ORDER BY id`+suffix, campaign, actor, identity)
	if err != nil {
		return nil, err
	}
	candidates, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (NutritionRation, error) {
		var r NutritionRation
		err := row.Scan(&r.ID, &r.Name, &r.Quantity, &r.Properties)
		return r, err
	})
	if err != nil || len(candidates) == 0 {
		return nil, err
	}
	transports, err := ReadTransports(ctx, db, campaign, lock)
	if err != nil {
		return nil, err
	}
	gear, err := readGear(ctx, db, campaign, actor, lock)
	if err != nil {
		return nil, err
	}
	var out []NutritionRation
	for _, r := range candidates {
		if carrierOf(transports, r.ID) != nil || !exactFields(r.Properties, "srd521_item", "srd521_acquisition") {
			continue
		}
		packed, err := packedOwner(gear, r.ID)
		if err != nil {
			return nil, err
		}
		if packed != uuid.Nil {
			continue
		}
		r.Source, err = ordinaryEquipmentPurchase(ctx, db, campaign, actor, r.ID, r.Properties, identity)
		if err != nil {
			return nil, err
		}
		if r.Source != uuid.Nil {
			out = append(out, r)
		}
	}
	return out, nil
}
