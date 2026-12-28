package game

import (
	"context"
	"encoding/json"

	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// givenItemKind is the acquisition kind of food and water the storyteller gave.
const givenItemKind = "given"

// readGivenNutritionItems returns the rations or waterskins that the
// storyteller put in the actor's inventory, each backed by its receipt.
func readGivenNutritionItems(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool, slug string) ([]NutritionRation, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF i"
	}
	rows, err := db.Query(ctx, `SELECT i.id,i.name,i.quantity,i.properties-'srd521_water_ounces',r.action_id FROM items i
 JOIN srd521_coin_receipts r ON r.campaign_id=i.campaign_id AND r.character_id=i.player_character_id AND r.kind=$4 AND r.action_id::text=i.properties#>>'{srd521_acquisition,receipt}'
  AND r.operands->>'item_id'=i.id::text AND (r.operands->>'quantity')::int>=i.quantity
 WHERE i.campaign_id=$1 AND i.player_character_id=$2 AND i.item_type='misc' AND i.rarity='common' AND NOT i.equipped AND i.quantity>0
  AND i.properties->>'srd521_id'=$3 AND i.properties#>>'{srd521_acquisition,kind}'=$5 ORDER BY i.id`+suffix, campaign, actor, slug, StoryItemReceipt, givenItemKind)
	if err != nil {
		return nil, err
	}
	given, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (NutritionRation, error) {
		var r NutritionRation
		err := row.Scan(&r.ID, &r.Name, &r.Quantity, &r.Properties, &r.Source)
		return r, err
	})
	if err != nil || len(given) == 0 {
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
	for _, r := range given {
		var props struct {
			Acquisition json.RawMessage `json:"srd521_acquisition"`
		}
		if carrierOf(transports, r.ID) != nil || !exactFields(r.Properties, "srd521_id", "srd521_acquisition") || json.Unmarshal(r.Properties, &props) != nil || !exactFields(props.Acquisition, "kind", "receipt") {
			continue
		}
		packed, err := packedOwner(gear, r.ID)
		if err != nil {
			return nil, err
		}
		if packed == uuid.Nil {
			out = append(out, r)
		}
	}
	return out, nil
}
