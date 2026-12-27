package db

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// EndedShape is a creature that a Polymorph or another shape spell no longer holds.
type EndedShape struct {
	ID   uuid.UUID
	Name string
}

// A shape is over for a creature that has died or outlived the spell. A Polymorph also
// ends with its Temporary Hit Points, and it and a Shapechange with the last Hit Point or
// the caster's Concentration, unless a glyph held it. Animal Shapes has no Concentration and lasts while its
// caster's record of the spell does. A True Polymorph needs its caster's Concentration
// until its time is up, and lasts from then on until something ends it (ReleasePolymorph).
// What is left of the shape's Hit Points goes with it. The saved shapes are
// srd521.Polymorphed: in a character's build, or on another creature's row; one that names
// no spell is a Polymorph.
const (
	endCharacterShapesSQL = `
WITH due AS (
  SELECT p.id FROM player_characters p
  WHERE p.campaign_id = $1 AND p.stats#>'{srd521,polymorph}' IS NOT NULL AND (
    p.status <> 'active' OR (p.stats#>>'{srd521,polymorph,until}')::bigint <= CASE WHEN p.stats#>>'{srd521,polymorph,spell}' = 'true-polymorph' THEN 0 ELSE $2 END
    OR CASE COALESCE(p.stats#>>'{srd521,polymorph,spell}', 'polymorph')
      WHEN 'true-polymorph' THEN (p.stats#>>'{srd521,polymorph,until}')::bigint > $2 AND NOT EXISTS (
        SELECT 1 FROM player_characters c
        WHERE c.campaign_id = p.campaign_id AND c.status = 'active' AND c.hp > 0
          AND c.stats#>>'{srd521,casting,concentration,id}' = p.stats#>>'{srd521,polymorph,cast}')
      WHEN 'animal-shapes' THEN NOT EXISTS (
        SELECT 1 FROM player_characters c
        WHERE c.campaign_id = p.campaign_id AND c.stats->'srd521_story_magic' @> jsonb_build_array(jsonb_build_object('cast_id', p.stats#>'{srd521,polymorph,cast}')))
      ELSE p.hp <= 0
        OR NOT p.stats->'srd521'->'polymorph' ? 'spell' AND COALESCE((p.stats#>>'{srd521_temp_hp,amount}')::int, 0) <= 0
        OR p.stats#>'{srd521,polymorph,unbound}' IS NULL AND NOT EXISTS (
          SELECT 1 FROM player_characters c
          WHERE c.campaign_id = p.campaign_id AND c.status = 'active' AND c.hp > 0
            AND c.stats#>>'{srd521,casting,concentration,id}' = p.stats#>>'{srd521,polymorph,cast}')
      END)
  ORDER BY p.id FOR UPDATE
), source AS (
  SELECT p.id, $3 || COALESCE(p.stats#>>'{srd521,polymorph,spell}', 'polymorph') AS spell
  FROM player_characters p JOIN due USING (id)
)
UPDATE player_characters p
SET stats = (p.stats #- '{srd521,polymorph}')
      - CASE WHEN p.stats#>>'{srd521_temp_hp,source}' = d.spell THEN 'srd521_temp_hp' ELSE '' END
      - CASE WHEN p.stats#>>'{srd521_temp_hp_offer,source}' = d.spell THEN 'srd521_temp_hp_offer' ELSE '' END,
    updated_at = clock_timestamp()
FROM source d
WHERE p.id = d.id AND p.campaign_id = $1
RETURNING p.id, p.name`

	endCreatureShapesSQL = `
WITH due AS (
  SELECT n.id FROM npcs n
  WHERE n.campaign_id = $1 AND n.properties ? 'srd521_polymorph' AND (
    NOT n.alive OR (n.properties#>>'{srd521_polymorph,until}')::bigint <= CASE WHEN n.properties#>>'{srd521_polymorph,spell}' = 'true-polymorph' THEN 0 ELSE $2 END
    OR CASE COALESCE(n.properties#>>'{srd521_polymorph,spell}', 'polymorph')
      WHEN 'true-polymorph' THEN COALESCE(n.hp, 1) <= 0 OR (n.properties#>>'{srd521_polymorph,until}')::bigint > $2 AND NOT EXISTS (
        SELECT 1 FROM player_characters c
        WHERE c.campaign_id = n.campaign_id AND c.status = 'active' AND c.hp > 0
          AND c.stats#>>'{srd521,casting,concentration,id}' = n.properties#>>'{srd521_polymorph,cast}')
      WHEN 'animal-shapes' THEN NOT EXISTS (
        SELECT 1 FROM player_characters c
        WHERE c.campaign_id = n.campaign_id AND c.stats->'srd521_story_magic' @> jsonb_build_array(jsonb_build_object('cast_id', n.properties#>'{srd521_polymorph,cast}')))
      ELSE COALESCE(n.hp, 1) <= 0 OR COALESCE((n.properties#>>'{srd521_polymorph,temp_hp}')::int, 0) <= 0
        OR n.properties#>'{srd521_polymorph,unbound}' IS NULL AND NOT EXISTS (
          SELECT 1 FROM player_characters c
          WHERE c.campaign_id = n.campaign_id AND c.status = 'active' AND c.hp > 0
            AND c.stats#>>'{srd521,casting,concentration,id}' = n.properties#>>'{srd521_polymorph,cast}')
      END)
  ORDER BY n.id FOR UPDATE
)
UPDATE npcs n SET
  properties = CASE WHEN ` + wasObject + ` THEN ` + revertedObject + ` ELSE n.properties - 'srd521_polymorph' END,
  alive = n.alive AND NOT ` + wasObject + `, hp = CASE WHEN ` + wasObject + ` THEN 0 ELSE n.hp END,
  location_id = CASE WHEN ` + wasObject + ` THEN NULL ELSE n.location_id END, updated_at = clock_timestamp()
FROM due d
WHERE n.id = d.id AND n.campaign_id = $1
RETURNING n.id, n.name`

	// A Druid's Wild Shape form lasts for its hours.
	endWildShapesSQL = `
UPDATE player_characters SET stats = stats #- '{srd521,features,wild_shape}', updated_at = clock_timestamp()
WHERE campaign_id = $1 AND (stats#>>'{srd521,features,wild_shape,until}')::bigint <= $2`

	// wasObject is a creature that True Polymorph made of an object. It is that object
	// again, out of every scene, like the ones Animate Objects animated.
	wasObject = `COALESCE(n.properties#>'{srd521_polymorph,object}' IS NOT NULL AND n.properties#>>'{srd521_polymorph,form}' <> '', false)`

	// A creature that True Polymorph made of an object is nobody's ally once it no longer
	// obeys: a creature like any other, for as long as the spell holds it.
	freeObjectCreaturesSQL = `
UPDATE npcs n SET properties = n.properties - 'srd521_summon' - 'srd521_target', updated_at = clock_timestamp()
WHERE n.campaign_id = $1 AND n.alive AND n.properties#>>'{srd521_summon,source}' = 'true-polymorph'
  AND (n.properties#>>'{srd521_summon,controlled_until}')::bigint <= $2`

	// Nothing is left to concentrate on once the one creature has its own shape.
	endShapelessConcentrationSQL = `
UPDATE player_characters c
SET stats = c.stats #- '{srd521,casting,concentration}', updated_at = clock_timestamp()
WHERE c.campaign_id = $1 AND c.stats#>>'{srd521,casting,concentration,spell}' IN ('polymorph', 'true-polymorph')
  AND NOT EXISTS (SELECT 1 FROM player_characters p WHERE p.campaign_id = c.campaign_id AND p.stats#>>'{srd521,polymorph,cast}' = c.stats#>>'{srd521,casting,concentration,id}')
  AND NOT EXISTS (SELECT 1 FROM npcs n WHERE n.campaign_id = c.campaign_id AND n.properties#>>'{srd521_polymorph,cast}' = c.stats#>>'{srd521,casting,concentration,id}')`

	// Animal Shapes goes on for the creatures that still have the shape it gave them, and
	// is over with the last one.
	endShapelessMagicSQL = `
WITH held AS (
  SELECT id::text, stats#>>'{srd521,polymorph,cast}' AS cast_id FROM player_characters WHERE campaign_id = $1 AND stats#>'{srd521,polymorph}' IS NOT NULL
  UNION ALL
  SELECT id::text, properties#>>'{srd521_polymorph,cast}' FROM npcs WHERE campaign_id = $1 AND properties ? 'srd521_polymorph'
), kept AS (
  SELECT c.id, (
    SELECT jsonb_agg(CASE WHEN m->>'spell' = 'animal-shapes' THEN jsonb_set(m, '{shape,ones}', o.ones) ELSE m END ORDER BY n)
    FROM jsonb_array_elements(c.stats->'srd521_story_magic') WITH ORDINALITY AS e(m, n)
    LEFT JOIN LATERAL (
      SELECT jsonb_agg(one ORDER BY i) AS ones FROM jsonb_array_elements(m#>'{shape,ones}') WITH ORDINALITY AS x(one, i)
      WHERE EXISTS (SELECT 1 FROM held h WHERE h.id = one->>'id' AND h.cast_id = m->>'cast_id')) o ON true
    WHERE m->>'spell' <> 'animal-shapes' OR o.ones IS NOT NULL) AS magic
  FROM player_characters c
  WHERE c.campaign_id = $1 AND c.stats->'srd521_story_magic' @> '[{"spell": "animal-shapes"}]'
)
UPDATE player_characters c
SET stats = CASE WHEN k.magic IS NULL THEN c.stats - 'srd521_story_magic' ELSE jsonb_set(c.stats, '{srd521_story_magic}', k.magic) END,
    updated_at = clock_timestamp()
FROM kept k
WHERE c.id = k.id AND k.magic IS DISTINCT FROM c.stats->'srd521_story_magic'`

	// A creature serves its caster through Planar Binding, Planar Ally or Simulacrum while the
	// caster's record of the spell lasts, and only a simulacrum has no other end. A bound
	// creature is then nobody's ally, and an ally goes back to its home plane. A simulacrum
	// melts, as it does at 0 Hit Points.
	endServiceSQL = `
WITH due AS (
  SELECT n.id, n.properties#>>'{srd521_summon,source}' = 'simulacrum' AS melts, n.properties#>>'{srd521_summon,source}' = 'planar-ally' AS leaves FROM npcs n
  WHERE n.campaign_id = $1 AND n.properties#>>'{srd521_summon,source}' IN ('planar-ally', 'planar-binding', 'simulacrum') AND (
    (NOT n.alive OR COALESCE(n.hp, 1) <= 0) AND n.properties#>>'{srd521_summon,source}' = 'simulacrum'
    OR n.alive AND ((n.properties#>>'{srd521_summon,controlled_until}')::bigint BETWEEN 1 AND $2 OR NOT EXISTS (
      SELECT 1 FROM player_characters c
      WHERE c.campaign_id = n.campaign_id AND c.stats->'srd521_story_magic' @> jsonb_build_array(jsonb_build_object('cast_id', n.properties#>'{srd521_summon,cast_id}')))))
  ORDER BY n.id FOR UPDATE
)
UPDATE npcs n SET
  properties = CASE WHEN d.melts THEN ` + revertedObject + ` ELSE n.properties - 'srd521_summon' - 'srd521_target' END,
  alive = n.alive AND NOT d.melts, hp = CASE WHEN d.melts THEN 0 ELSE n.hp END,
  location_id = CASE WHEN d.melts OR d.leaves THEN NULL ELSE n.location_id END, updated_at = clock_timestamp()
FROM due d
WHERE n.id = d.id AND n.campaign_id = $1`

	// Without a living servant the spell is over for its caster too. An ally that hasn't agreed
	// to a service has no bond, and one that another spell binds is no longer an ally.
	endServantlessMagicSQL = `
WITH kept AS (
  SELECT c.id, (
    SELECT jsonb_agg(m ORDER BY n) FROM jsonb_array_elements(c.stats->'srd521_story_magic') WITH ORDINALITY AS e(m, n)
    WHERE m->>'spell' NOT IN ('planar-ally', 'planar-binding', 'simulacrum') OR EXISTS (
      SELECT 1 FROM npcs s WHERE s.campaign_id = $1 AND s.alive AND (s.properties#>>'{srd521_summon,cast_id}' = m->>'cast_id'
        OR m->>'spell' = 'planar-ally' AND NOT m ? 'until' AND s.id::text = m#>>'{servant,id}' AND NOT s.properties ? 'srd521_summon'))) AS magic
  FROM player_characters c
  WHERE c.campaign_id = $1 AND (c.stats->'srd521_story_magic' @> '[{"spell": "planar-ally"}]' OR c.stats->'srd521_story_magic' @> '[{"spell": "planar-binding"}]' OR c.stats->'srd521_story_magic' @> '[{"spell": "simulacrum"}]')
)
UPDATE player_characters c
SET stats = CASE WHEN k.magic IS NULL THEN c.stats - 'srd521_story_magic' ELSE jsonb_set(c.stats, '{srd521_story_magic}', k.magic) END,
    updated_at = clock_timestamp()
FROM kept k
WHERE c.id = k.id AND k.magic IS DISTINCT FROM c.stats->'srd521_story_magic'`

	// revertedObject is what stays of a creature n that is an object again.
	revertedObject = `'{"srd521_reverted_object":{}}'::jsonb || (n.properties - 'srd521_polymorph' - 'srd521_summon' - 'srd521_target' - 'srd521_death' - 'srd521_conditions')`

	// shapeSource and the spell's slug are the source of the shape's Hit Points in a
	// character's pool (srd521.Polymorphed.Source).
	shapeSource = "srd-5.2.1:content/spells/"
)

// ReleasePolymorph makes the shape of one creature run out at once. SettlePolymorphs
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

// SendHome takes the creature that a cast of Planar Ally brought back to its home plane:
// its row stays, in no place. Nobody sends home one that another spell binds.
func SendHome(ctx context.Context, database DBTX, campaignID, id uuid.UUID, cast string) error {
	_, err := database.Exec(ctx, `UPDATE npcs SET location_id = NULL, properties = properties - 'srd521_summon' - 'srd521_target', updated_at = clock_timestamp()
WHERE id = $1 AND campaign_id = $2 AND alive AND COALESCE(properties#>>'{srd521_summon,cast_id}', $3) = $3`, ToPgUUID(id), ToPgUUID(campaignID), cast)
	return err
}

// SettlePolymorphs gives every creature that its spell no longer holds at campaign
// second now its own shape back, and returns them by name. A spell that holds nobody any
// longer is over for its caster. It does the same for creatures that serve a caster, and
// ends the Wild Shape forms whose time is over.
func SettlePolymorphs(ctx context.Context, database DBTX, campaignID uuid.UUID, now int) ([]EndedShape, error) {
	var ended []EndedShape
	for _, q := range []struct {
		sql  string
		args []any
	}{{endCharacterShapesSQL, []any{ToPgUUID(campaignID), now, shapeSource}}, {endCreatureShapesSQL, []any{ToPgUUID(campaignID), now}}} {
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
	for _, sql := range []string{endWildShapesSQL, freeObjectCreaturesSQL, endServiceSQL} {
		if _, err := database.Exec(ctx, sql, ToPgUUID(campaignID), now); err != nil {
			return ended, err
		}
	}
	for _, sql := range []string{endShapelessConcentrationSQL, endShapelessMagicSQL, endServantlessMagicSQL} {
		if _, err := database.Exec(ctx, sql, ToPgUUID(campaignID)); err != nil {
			return ended, err
		}
	}
	return ended, nil
}
