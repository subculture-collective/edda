package db

import (
	"context"

	"github.com/google/uuid"
)

// fightActiveSQL reports whether the campaign's newest saved encounter is
// still running, read the way game.ReadEncounter finds it.
const fightActiveSQL = `
SELECT COALESCE((SELECT data->>'status'='active' FROM (
  (SELECT call->'Result'->'encounter' AS data, l.turn_number, t.position
   FROM session_logs l CROSS JOIN LATERAL jsonb_array_elements(COALESCE(l.tool_calls,'[]'::jsonb)) WITH ORDINALITY AS t(call,position)
   WHERE l.campaign_id=$1 AND call->'Result' ? 'encounter' ORDER BY l.turn_number DESC, t.position DESC LIMIT 1)
  UNION ALL
  (SELECT state, turn_number, 9223372036854775807::bigint FROM srd521_private_encounter_snapshots
   WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1)
) states ORDER BY turn_number DESC, position DESC LIMIT 1), false)
`

// A live Regenerate (srd521.RegenerateRecord) gives 1 Hit Point for every 6
// seconds of campaign time up to its end. In a fight ($2) the turn start pays
// it instead, so the time only counts as paid. The dead regain nothing, and neither does
// anybody a Mummy's Rotting Fist cursed (srd521.RottingFistHolders).
const (
	regenerationTime = `
WITH now AS (
  SELECT COALESCE((SELECT (t.day-1)::bigint*86400 + t.hour*3600 + t.minute*60 + t.second FROM campaign_time t WHERE t.campaign_id = $1), 28800) AS s
), `

	regenerateCharactersSQL = regenerationTime + `held AS (
  SELECT p.id, now.s AS s, (p.stats#>>'{srd521_regenerate,ends_at}')::bigint AS ends, (p.stats#>>'{srd521_regenerate,paid_at}')::bigint AS paid,
         $2::boolean OR COALESCE(p.stats#>'{srd521_death_saves,dead}'='true'::jsonb, false) OR p.stats @> '{"srd521_curses":[{"source":"srd-5.2.1:content/monsters/mummy"}]}' AS idle, p.hp, p.max_hp
  FROM player_characters p CROSS JOIN now WHERE p.campaign_id = $1 AND p.stats ? 'srd521_regenerate'
), due AS (
  SELECT h.*, CASE WHEN h.idle THEN 0 ELSE GREATEST((LEAST(h.s, h.ends) - h.paid)/6, 0) END AS ticks FROM held h
), pay AS (
  SELECT d.id, d.hp, d.s >= d.ends AS over,
         CASE WHEN d.idle THEN GREATEST(LEAST(d.s, d.ends), d.paid) ELSE d.paid + d.ticks*6 END AS paid_to,
         d.paid, LEAST(d.ticks, GREATEST(d.max_hp - d.hp, 0))::int AS gain
  FROM due d
)
UPDATE player_characters p SET
  hp = p.hp + pay.gain,
  stats = (SELECT CASE WHEN pay.over THEN woken.v - 'srd521_regenerate' ELSE jsonb_set(woken.v, '{srd521_regenerate,paid_at}', to_jsonb(pay.paid_to)) END
    FROM (SELECT CASE WHEN pay.hp <= 0 AND pay.gain > 0
      THEN (p.stats - 'srd521_death_saves' - 'srd521_death') #- '{srd521_conditions,unconscious}' ELSE p.stats END AS v) woken),
  updated_at = clock_timestamp()
FROM pay
WHERE p.id = pay.id AND p.campaign_id = $1 AND (pay.over OR pay.paid_to <> pay.paid)
`

	regenerateCreaturesSQL = regenerationTime + `held AS (
  SELECT n.id, now.s AS s, (n.properties#>>'{srd521_regenerate,ends_at}')::bigint AS ends, (n.properties#>>'{srd521_regenerate,paid_at}')::bigint AS paid,
         $2::boolean OR NOT n.alive OR n.properties @> '{"srd521_curses":[{"source":"srd-5.2.1:content/monsters/mummy"}]}' AS idle, COALESCE(n.hp, 0) AS hp, (n.properties#>>'{srd521_regenerate,max_hp}')::int AS max_hp
  FROM npcs n CROSS JOIN now WHERE n.campaign_id = $1 AND n.properties ? 'srd521_regenerate'
), due AS (
  SELECT h.*, CASE WHEN h.idle THEN 0 ELSE GREATEST((LEAST(h.s, h.ends) - h.paid)/6, 0) END AS ticks FROM held h
), pay AS (
  SELECT d.id, d.s >= d.ends AS over,
         CASE WHEN d.idle THEN GREATEST(LEAST(d.s, d.ends), d.paid) ELSE d.paid + d.ticks*6 END AS paid_to,
         d.paid, LEAST(d.ticks, GREATEST(d.max_hp - d.hp, 0))::int AS gain
  FROM due d
)
UPDATE npcs n SET
  hp = CASE WHEN pay.gain > 0 THEN n.hp + pay.gain ELSE n.hp END,
  properties = CASE WHEN pay.over THEN n.properties - 'srd521_regenerate' ELSE jsonb_set(n.properties, '{srd521_regenerate,paid_at}', to_jsonb(pay.paid_to)) END,
  updated_at = clock_timestamp()
FROM pay
WHERE n.id = pay.id AND n.campaign_id = $1 AND (pay.over OR pay.paid_to <> pay.paid)
`
)

// SettleRegeneration pays the Regenerate healing the campaign clock has
// passed. ExpireTimedConditions calls it, so every writer of the clock does.
func SettleRegeneration(ctx context.Context, database DBTX, campaignID uuid.UUID) error {
	var fighting bool
	if err := database.QueryRow(ctx, fightActiveSQL, ToPgUUID(campaignID)).Scan(&fighting); err != nil {
		return err
	}
	if _, err := database.Exec(ctx, regenerateCharactersSQL, ToPgUUID(campaignID), fighting); err != nil {
		return err
	}
	_, err := database.Exec(ctx, regenerateCreaturesSQL, ToPgUUID(campaignID), fighting)
	return err
}
