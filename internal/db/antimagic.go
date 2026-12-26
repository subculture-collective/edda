package db

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// releaseQuelledSQL gives the characters whose Antimagic Field is over their own magic
// back (srd521.QuelledMagic): the records of their stats, Light and Produce Flame, their
// story spells, the conditions of ongoing spells, and the Hit Points that Aid and Heroes'
// Feast add to their maximum, without healing. A field is over once its caster no longer
// concentrates on it.
const releaseQuelledSQL = `
WITH clock AS (
  SELECT COALESCE((SELECT (t.day-1)::bigint*86400 + t.hour*3600 + t.minute*60 + t.second FROM campaign_time t WHERE t.campaign_id = $1), 28800) AS s
), over AS (
  SELECT p.id, p.stats->'srd521_quelled' AS q, p.stats - 'srd521_quelled' AS stats
  FROM player_characters p CROSS JOIN clock
  WHERE p.campaign_id = $1 AND p.stats ? 'srd521_quelled'
    AND NOT COALESCE(p.stats#>>'{srd521,casting,concentration,id}' = p.stats#>>'{srd521_quelled,cast_id}'
      AND (p.stats#>>'{srd521,casting,concentration,expires_at}')::bigint > clock.s, false)
), given AS (
  SELECT over.id, COALESCE((over.q->>'bonus')::int, 0) AS bonus, freed.v AS stats
  FROM over
  CROSS JOIN LATERAL (SELECT COALESCE(over.q->'keys', '{}'::jsonb) || over.stats AS v) keys
  CROSS JOIN LATERAL (SELECT CASE WHEN over.q ? 'light' THEN jsonb_set(keys.v, '{srd521,casting,light}', over.q->'light') ELSE keys.v END AS v) light
  CROSS JOIN LATERAL (SELECT CASE WHEN over.q ? 'flame' THEN jsonb_set(light.v, '{srd521,casting,spell_cohort,flame}', over.q->'flame') ELSE light.v END AS v) flame
  CROSS JOIN LATERAL (SELECT CASE WHEN over.q ? 'story' THEN jsonb_set(flame.v, '{srd521_story_magic}', COALESCE(flame.v->'srd521_story_magic', '[]'::jsonb) || (over.q->'story')) ELSE flame.v END AS v) story
  CROSS JOIN LATERAL (SELECT CASE WHEN jsonb_path_exists(story.v, '$.srd521_conditions.instances[*].quelled')
    THEN jsonb_set(story.v, '{srd521_conditions,instances}', (SELECT jsonb_agg(i.value - 'quelled' ORDER BY i.n) FROM jsonb_array_elements(story.v#>'{srd521_conditions,instances}') WITH ORDINALITY i(value, n)))
    ELSE story.v END AS v) freed
)
UPDATE player_characters p SET max_hp = p.max_hp + given.bonus, stats = given.stats, updated_at = clock_timestamp()
FROM given
WHERE p.id = given.id AND p.campaign_id = $1
RETURNING p.id
`

// releaseQuelled ends what an Antimagic Field suppresses on its caster once the field is
// over, and returns those casters. An effect whose own time ran out meanwhile ends with the
// clock's other effects, so the caller expires those next.
func releaseQuelled(ctx context.Context, database DBTX, campaign uuid.UUID) ([]uuid.UUID, error) {
	rows, err := database.Query(ctx, releaseQuelledSQL, ToPgUUID(campaign))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// SettleQuelled gives the casters whose Antimagic Field is over their own magic back, ends
// what ran out inside the field, and returns those casters. A clock that passes the end of
// a field does it too (ExpireAid).
func SettleQuelled(ctx context.Context, database DBTX, campaign uuid.UUID) ([]uuid.UUID, error) {
	freed, err := releaseQuelled(ctx, database, campaign)
	if err != nil || len(freed) == 0 {
		return nil, err
	}
	if err := ExpireAid(ctx, database, campaign); err != nil {
		return nil, err
	}
	return freed, ExpirePotions(ctx, database, campaign)
}
