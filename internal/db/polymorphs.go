package db

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EndedShape is a creature that a Polymorph no longer holds.
type EndedShape struct {
	ID   uuid.UUID
	Name string
}

// A Polymorph is over for a creature that has died, has no Temporary Hit Points left or
// outlived the hour, and for every creature whose caster's Concentration on it is over.
// What is left of the Beast's Hit Points goes with it. The saved shapes are
// srd521.Polymorphed: in a character's build, or on another creature's row.
const (
	endCharacterShapesSQL = `
WITH due AS (
  SELECT p.id FROM player_characters p
  WHERE p.campaign_id = $1 AND p.stats#>'{srd521,polymorph}' IS NOT NULL AND (
    p.status <> 'active' OR p.hp <= 0 OR COALESCE((p.stats#>>'{srd521_temp_hp,amount}')::int, 0) <= 0
    OR (p.stats#>>'{srd521,polymorph,until}')::bigint <= $2
    OR NOT EXISTS (
      SELECT 1 FROM player_characters c
      WHERE c.campaign_id = p.campaign_id AND c.status = 'active' AND c.hp > 0
        AND c.stats#>>'{srd521,casting,concentration,id}' = p.stats#>>'{srd521,polymorph,cast}'))
  ORDER BY p.id FOR UPDATE
)
UPDATE player_characters p
SET stats = (p.stats #- '{srd521,polymorph}')
      - CASE WHEN p.stats#>>'{srd521_temp_hp,source}' = $3 THEN 'srd521_temp_hp' ELSE '' END
      - CASE WHEN p.stats#>>'{srd521_temp_hp_offer,source}' = $3 THEN 'srd521_temp_hp_offer' ELSE '' END,
    updated_at = clock_timestamp()
FROM due d
WHERE p.id = d.id AND p.campaign_id = $1
RETURNING p.id, p.name`

	endCreatureShapesSQL = `
WITH due AS (
  SELECT n.id FROM npcs n
  WHERE n.campaign_id = $1 AND n.properties ? 'srd521_polymorph' AND (
    NOT n.alive OR COALESCE(n.hp, 1) <= 0 OR COALESCE((n.properties#>>'{srd521_polymorph,temp_hp}')::int, 0) <= 0
    OR (n.properties#>>'{srd521_polymorph,until}')::bigint <= $2
    OR NOT EXISTS (
      SELECT 1 FROM player_characters c
      WHERE c.campaign_id = n.campaign_id AND c.status = 'active' AND c.hp > 0
        AND c.stats#>>'{srd521,casting,concentration,id}' = n.properties#>>'{srd521_polymorph,cast}'))
  ORDER BY n.id FOR UPDATE
)
UPDATE npcs n SET properties = n.properties - 'srd521_polymorph', updated_at = clock_timestamp()
FROM due d
WHERE n.id = d.id AND n.campaign_id = $1
RETURNING n.id, n.name`

	// Nothing is left to concentrate on once the one creature has its own shape.
	endShapelessConcentrationSQL = `
UPDATE player_characters c
SET stats = c.stats #- '{srd521,casting,concentration}', updated_at = clock_timestamp()
WHERE c.campaign_id = $1 AND c.stats#>>'{srd521,casting,concentration,spell}' = 'polymorph'
  AND NOT EXISTS (SELECT 1 FROM player_characters p WHERE p.campaign_id = c.campaign_id AND p.stats#>>'{srd521,polymorph,cast}' = c.stats#>>'{srd521,casting,concentration,id}')
  AND NOT EXISTS (SELECT 1 FROM npcs n WHERE n.campaign_id = c.campaign_id AND n.properties#>>'{srd521_polymorph,cast}' = c.stats#>>'{srd521,casting,concentration,id}')`

	// polymorphSource is srd521.PolymorphSource, the source of the Beast's Hit Points in a
	// character's pool.
	polymorphSource = "srd-5.2.1:content/spells/polymorph"
)

// ReleasePolymorph makes the Polymorph on one creature run out at once. SettlePolymorphs
// then ends it.
func ReleasePolymorph(ctx context.Context, database DBTX, campaignID, id uuid.UUID) error {
	for _, q := range []string{
		`UPDATE player_characters SET stats = jsonb_set(stats, '{srd521,polymorph,until}', '0'), updated_at = clock_timestamp() WHERE id = $1 AND campaign_id = $2 AND stats#>'{srd521,polymorph}' IS NOT NULL`,
		`UPDATE npcs SET properties = jsonb_set(properties, '{srd521_polymorph,until}', '0'), updated_at = clock_timestamp() WHERE id = $1 AND campaign_id = $2 AND properties ? 'srd521_polymorph'`,
	} {
		if _, err := database.Exec(ctx, q, ToPgUUID(id), ToPgUUID(campaignID)); err != nil {
			return err
		}
	}
	return nil
}

// SettlePolymorphs gives every creature that a Polymorph no longer holds at campaign
// second now its own shape back, and returns them by name. A caster whose Polymorph
// holds nobody stops concentrating on it.
func SettlePolymorphs(ctx context.Context, database DBTX, campaignID uuid.UUID, now int) ([]EndedShape, error) {
	var ended []EndedShape
	for _, q := range []struct {
		sql  string
		args []any
	}{{endCharacterShapesSQL, []any{ToPgUUID(campaignID), now, polymorphSource}}, {endCreatureShapesSQL, []any{ToPgUUID(campaignID), now}}} {
		rows, err := database.Query(ctx, q.sql, q.args...)
		if err != nil {
			return nil, err
		}
		found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[EndedShape])
		if err != nil {
			return nil, err
		}
		ended = append(ended, found...)
	}
	slices.SortFunc(ended, func(a, b EndedShape) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID.String(), b.ID.String()))
	})
	_, err := database.Exec(ctx, endShapelessConcentrationSQL, ToPgUUID(campaignID))
	return ended, err
}
