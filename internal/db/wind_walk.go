package db

import (
	"context"

	"github.com/google/uuid"
)

const (
	// windWalkCloudSQL reports the creature whose Wind Walk is w (srd521.WindWalk) a cloud
	// at second s.
	windWalkCloudSQL = `(w->>'cloud')::boolean <> (s < COALESCE((w->>'turning')::bigint, 0))`

	// endCharacterWindWalksSQL ends the Wind Walks that are over by second $2 on
	// characters. A cloud whose height the owner ruled sinks 600 feet
	// (srd521.WindWalkDescent) gently: ExpireCastingEffects lands it, or has it fall the
	// rest of the way.
	endCharacterWindWalksSQL = `
WITH due AS (
  SELECT p.id, p.stats->'srd521_wind_walk' AS w, (p.stats#>>'{srd521_wind_walk,until}')::bigint AS s
  FROM player_characters p
  WHERE p.campaign_id = $1 AND (p.stats#>>'{srd521_wind_walk,until}')::bigint <= $2
  ORDER BY p.id FOR UPDATE
)
UPDATE player_characters p
SET stats = (p.stats - 'srd521_wind_walk') || CASE WHEN p.stats ? 'srd521_fly_landing' AND ` + windWalkCloudSQL + `
      THEN jsonb_build_object('srd521_fly_landing', (p.stats->'srd521_fly_landing') || CASE WHEN (p.stats#>>'{srd521_fly_landing,height_feet}')::int <= 600
        THEN '{"gentle": true}'::jsonb ELSE '{"sunk": 600}'::jsonb END)
      ELSE '{}'::jsonb END,
    updated_at = clock_timestamp()
FROM due
WHERE p.id = due.id AND p.campaign_id = $1`

	endCreatureWindWalksSQL = `
UPDATE npcs SET properties = properties - 'srd521_wind_walk', updated_at = clock_timestamp()
WHERE campaign_id = $1 AND (properties#>>'{srd521_wind_walk,until}')::bigint <= $2`
)

// SettleWindWalks ends Wind Walk on every creature it no longer holds at campaign second
// now.
func SettleWindWalks(ctx context.Context, database DBTX, campaignID uuid.UUID, now int) error {
	for _, sql := range []string{endCharacterWindWalksSQL, endCreatureWindWalksSQL} {
		if _, err := database.Exec(ctx, sql, ToPgUUID(campaignID), now); err != nil {
			return err
		}
	}
	return nil
}
