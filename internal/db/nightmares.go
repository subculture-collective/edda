package db

import (
	"context"

	"github.com/google/uuid"
)

// settleNightmaresSQL wakes the creatures that had a nightmare
// (srd521.Nightmare) once their sleep is over, and those of $2 at once. Waking
// deals the Psychic damage, which can kill.
const settleNightmaresSQL = `
WITH now AS (
  SELECT COALESCE((SELECT (t.day-1)::bigint*86400 + t.hour*3600 + t.minute*60 + t.second FROM campaign_time t WHERE t.campaign_id = $1), 28800) AS s
), due AS (
  SELECT n.id, LEAST(now.s, (n.properties#>>'{srd521_nightmare,wakes}')::bigint) AS woke,
         (n.properties#>>'{srd521_nightmare,damage}')::int AS damage
  FROM npcs n CROSS JOIN now
  WHERE n.campaign_id = $1 AND n.alive AND n.hp > 0 AND n.properties ? 'srd521_nightmare' AND NOT n.properties->'srd521_nightmare' ? 'woke'
    AND ((n.properties#>>'{srd521_nightmare,wakes}')::bigint <= now.s OR n.id = ANY($2::uuid[]))
)
UPDATE npcs n
SET hp = GREATEST(n.hp - d.damage, 0), alive = n.hp > d.damage,
    properties = jsonb_set(n.properties, '{srd521_nightmare,woke}', to_jsonb(d.woke))
      || CASE WHEN n.hp > d.damage THEN '{}'::jsonb
         ELSE jsonb_build_object('srd521_death', jsonb_build_object('profile', 'death-v1', 'died_at', d.woke, 'cause', 'damage')) END,
    updated_at = clock_timestamp()
FROM due d
WHERE n.id = d.id AND n.campaign_id = $1
RETURNING n.id, n.hp
`

// SettleNightmares wakes the sleepers whose nightmare ends by now, and those in
// woken whatever the time. It returns the Hit Points each one woke with.
// ExpireTimedConditions calls it, so every writer of the clock does.
func SettleNightmares(ctx context.Context, database DBTX, campaignID uuid.UUID, woken []uuid.UUID) (map[uuid.UUID]int, error) {
	if woken == nil {
		woken = []uuid.UUID{}
	}
	rows, err := database.Query(ctx, settleNightmaresSQL, ToPgUUID(campaignID), woken)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]int{}
	for rows.Next() {
		var id uuid.UUID
		var hp int
		if err := rows.Scan(&id, &hp); err != nil {
			return nil, err
		}
		out[id] = hp
	}
	return out, rows.Err()
}
