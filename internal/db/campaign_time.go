package db

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// advanceCampaignTimeSQL adds $2 minutes to the campaign clock in one
// statement. A campaign without a clock row starts at day 1, 08:00.
//
// The SRD rules clock reads the time and later writes an absolute value while
// it holds the campaign row FOR UPDATE. Adding in SQL alone could land between
// the two and be overwritten, so this takes a conflicting campaign row lock
// before it touches campaign_time. That order also avoids a deadlock when the
// clock row does not exist yet. FOR NO KEY UPDATE still lets unrelated rows
// that reference the campaign be inserted.
//
// The update leaves campaign_time.second alone on purpose: adding whole
// minutes keeps the SRD rules clock's absolute-second expiries exact.
const advanceCampaignTimeSQL = `
WITH locked AS (
  SELECT id FROM campaigns WHERE id = $1 FOR NO KEY UPDATE
)
INSERT INTO campaign_time AS t (campaign_id, day, hour, minute)
SELECT id, 1 + (480 + $2::bigint) / 1440, (480 + $2::bigint) / 60 % 24, $2::bigint % 60 FROM locked
ON CONFLICT (campaign_id) DO UPDATE
SET day = t.day + (t.hour * 60 + t.minute + $2::bigint) / 1440,
    hour = (t.hour * 60 + t.minute + $2::bigint) / 60 % 24,
    minute = (t.minute + $2::bigint) % 60,
    updated_at = now()
RETURNING day, hour, minute
`

// AdvanceCampaignTime atomically adds non-negative hours and minutes to the
// campaign clock and returns the new time.
func AdvanceCampaignTime(ctx context.Context, database DBTX, campaignID uuid.UUID, hours, minutes int) (day, hour, minute int, err error) {
	// Larger values could wrap the minute total; the day column rejects far
	// smaller ones.
	if hours > math.MaxInt32 || minutes > math.MaxInt32 {
		return 0, 0, 0, fmt.Errorf("advance of %d hours %d minutes is too large", hours, minutes)
	}
	delta := int64(hours)*60 + int64(minutes)
	if err = database.QueryRow(ctx, advanceCampaignTimeSQL, ToPgUUID(campaignID), delta).Scan(&day, &hour, &minute); err != nil {
		return day, hour, minute, err
	}
	if err = ExpireAid(ctx, database, campaignID); err != nil {
		return day, hour, minute, err
	}
	if err = ExpireTimedConditions(ctx, database, campaignID); err != nil {
		return day, hour, minute, err
	}
	if err = ExpirePotions(ctx, database, campaignID); err != nil {
		return day, hour, minute, err
	}
	return day, hour, minute, ExpireCastingEffects(ctx, database, campaignID)
}

// expireAidSQL ends every applying Aid the campaign clock has passed. Its bonus
// leaves the Hit Point maximum, and current Hit Points are capped there. Aid
// casts don't combine (srd521.StackAid): the most potent of the character's
// other live Aid casts, the latest of equal ones, then applies on its own clock
// and its bonus returns to the maximum, without healing. Expired waiting casts
// are dropped.
const expireAidSQL = `
WITH now AS (
  SELECT (t.day-1)::bigint*86400 + t.hour*3600 + t.minute*60 + t.second AS s
  FROM campaign_time t WHERE t.campaign_id = $1
), waiting AS (
  SELECT p.id, w.e, w.n
  FROM player_characters p, now,
       jsonb_array_elements(COALESCE(p.stats#>'{srd521_aid,suppressed}', '[]'::jsonb)) WITH ORDINALITY w(e, n)
  WHERE p.campaign_id = $1 AND (p.stats#>>'{srd521_aid,expires_at}')::int <= now.s
    AND (w.e->>'expires_at')::int > now.s
), due AS (
  SELECT p.id, (p.stats#>>'{srd521_aid,bonus}')::int AS old,
         (SELECT w.n FROM waiting w WHERE w.id = p.id
          ORDER BY (w.e->>'bonus')::int DESC, COALESCE((w.e->>'started_at')::int, 0) DESC, w.n DESC LIMIT 1) AS pick
  FROM player_characters p, now
  WHERE p.campaign_id = $1 AND (p.stats#>>'{srd521_aid,expires_at}')::int <= now.s
), resumed AS (
  SELECT d.id, d.old, w.e AS next,
         (SELECT jsonb_agg(o.e ORDER BY o.n) FROM waiting o WHERE o.id = d.id AND o.n <> d.pick) AS rest
  FROM due d LEFT JOIN waiting w ON w.id = d.id AND w.n = d.pick
)
UPDATE player_characters p
SET max_hp = p.max_hp - r.old + COALESCE((r.next->>'bonus')::int, 0),
    hp = LEAST(p.hp, p.max_hp - r.old + COALESCE((r.next->>'bonus')::int, 0)),
    stats = CASE WHEN r.next IS NULL THEN p.stats - 'srd521_aid'
            ELSE jsonb_set(p.stats, '{srd521_aid}', r.next || CASE WHEN r.rest IS NULL THEN '{}'::jsonb ELSE jsonb_build_object('suppressed', r.rest) END) END,
    updated_at = clock_timestamp()
FROM resumed r
WHERE p.id = r.id AND p.campaign_id = $1
`

// expireFeastSQL is the same for Heroes' Feast, whose Hit Point bonus has the
// same shape under its own key (srd521.FeastKey).
var expireFeastSQL = strings.ReplaceAll(expireAidSQL, "srd521_aid", "srd521_feast")

// ExpireAid ends the Aid and Heroes' Feast effects the saved campaign clock has
// passed. Every writer of that clock calls it in the same transaction. An Antimagic Field
// that the clock has passed gives back what it suppressed first.
func ExpireAid(ctx context.Context, database DBTX, campaignID uuid.UUID) error {
	if _, err := releaseQuelled(ctx, database, campaignID); err != nil {
		return err
	}
	if _, err := database.Exec(ctx, expireAidSQL, ToPgUUID(campaignID)); err != nil {
		return err
	}
	_, err := database.Exec(ctx, expireFeastSQL, ToPgUUID(campaignID))
	return err
}

// expirePotionsSQL takes every potion the campaign clock has passed out of its
// drinker's list (srd521.PotionsKey). A Potion of Heroism's Temporary Hit Points
// end with it, held or still on offer. The effects of worn items are in the same
// list (srd521.PotionEffect.Item). Winged Boots whose hour is over set their
// wearer down unharmed: the height the GM ruled gets the gentle mark that
// ExpireCastingEffects reads.
const expirePotionsSQL = `
WITH now AS (
  SELECT (t.day-1)::bigint*86400 + t.hour*3600 + t.minute*60 + t.second AS s
  FROM campaign_time t WHERE t.campaign_id = $1
), kept AS (
  SELECT p.id, jsonb_agg(e.value ORDER BY e.n) FILTER (WHERE (e.value->>'expires_at')::bigint > now.s) AS live,
         bool_or((e.value->>'expires_at')::bigint <= now.s AND e.value->>'potion' = 'potion-of-heroism') AS heroism,
         bool_or((e.value->>'expires_at')::bigint <= now.s AND e.value->>'potion' = 'winged-boots') AS boots
  FROM player_characters p CROSS JOIN now
  CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(p.stats->'srd521_potions') = 'array'
    THEN p.stats->'srd521_potions' ELSE '[]'::jsonb END) WITH ORDINALITY e(value, n)
  WHERE p.campaign_id = $1
  GROUP BY p.id
  HAVING bool_or((e.value->>'expires_at')::bigint <= now.s)
)
UPDATE player_characters p
SET stats = (CASE WHEN kept.live IS NULL THEN p.stats - 'srd521_potions' ELSE jsonb_set(p.stats, '{srd521_potions}', kept.live) END
      || CASE WHEN kept.boots AND p.stats ? 'srd521_fly_landing'
         THEN jsonb_build_object('srd521_fly_landing', p.stats->'srd521_fly_landing' || '{"gentle": true}') ELSE '{}' END)
      - ARRAY(SELECT pool FROM unnest(ARRAY['srd521_temp_hp', 'srd521_temp_hp_offer']) pool
              WHERE kept.heroism AND p.stats#>>ARRAY[pool, 'source'] = 'srd-5.2.1:content/items/potion-of-heroism'),
    updated_at = clock_timestamp()
FROM kept
WHERE p.id = kept.id AND p.campaign_id = $1
`

// ExpirePotions ends the potions the saved campaign clock has passed. Every
// writer of that clock calls it in the same transaction.
func ExpirePotions(ctx context.Context, database DBTX, campaignID uuid.UUID) error {
	_, err := database.Exec(ctx, expirePotionsSQL, ToPgUUID(campaignID))
	return err
}

// expireTimedConditionsSQL removes every condition instance whose Until the
// campaign clock has passed, such as a Sting's Poisoned. A character's other
// conditions stay.
const expireTimedConditionsSQL = `
WITH now AS (
  SELECT (t.day-1)::bigint*86400 + t.hour*3600 + t.minute*60 + t.second AS s
  FROM campaign_time t WHERE t.campaign_id = $1
), kept AS (
  SELECT p.id, jsonb_agg(i.value ORDER BY i.n) FILTER (WHERE COALESCE((i.value->>'until')::bigint > now.s, true)) AS instances
  FROM player_characters p CROSS JOIN now
  CROSS JOIN LATERAL jsonb_array_elements(CASE WHEN jsonb_typeof(p.stats#>'{srd521_conditions,instances}') = 'array'
    THEN p.stats#>'{srd521_conditions,instances}' ELSE '[]'::jsonb END) WITH ORDINALITY i(value, n)
  WHERE p.campaign_id = $1
  GROUP BY p.id
  HAVING bool_or(COALESCE((i.value->>'until')::bigint <= now.s, false))
)
UPDATE player_characters p
SET stats = CASE WHEN kept.instances IS NULL THEN p.stats #- '{srd521_conditions,instances}'
      ELSE jsonb_set(p.stats, '{srd521_conditions,instances}', kept.instances) END,
    updated_at = clock_timestamp()
FROM kept
WHERE p.id = kept.id AND p.campaign_id = $1
`

// expireWishStressSQL gives the Strength back to the casters whose weakness after a Wish
// (srd521.WishStress) the campaign clock has passed. A record that holds nothing else goes.
const expireWishStressSQL = `
WITH now AS (
  SELECT (t.day-1)::bigint*86400 + t.hour*3600 + t.minute*60 + t.second AS s
  FROM campaign_time t WHERE t.campaign_id = $1
)
UPDATE player_characters p
SET stats = CASE WHEN p.stats#>'{srd521_wish_stress,strained}' = 'true'::jsonb OR p.stats#>'{srd521_wish_stress,lost}' = 'true'::jsonb
      THEN jsonb_set(p.stats, '{srd521_wish_stress,recovers_at}', '0') ELSE p.stats - 'srd521_wish_stress' END,
    updated_at = clock_timestamp()
FROM now
WHERE p.campaign_id = $1 AND (p.stats#>>'{srd521_wish_stress,recovers_at}')::bigint BETWEEN 1 AND now.s
`

// ExpireTimedConditions ends the timed conditions the saved campaign clock has
// passed, and the weakness that a Wish leaves. Every writer of that clock calls it in the
// same transaction.
func ExpireTimedConditions(ctx context.Context, database DBTX, campaignID uuid.UUID) error {
	for _, expire := range []string{expireTimedConditionsSQL, expireWishStressSQL} {
		if _, err := database.Exec(ctx, expire, ToPgUUID(campaignID)); err != nil {
			return err
		}
	}
	if err := SettleRegeneration(ctx, database, campaignID); err != nil {
		return err
	}
	if _, err := SettleNightmares(ctx, database, campaignID, nil); err != nil {
		return err
	}
	return SettleKnockOuts(ctx, database, campaignID)
}

// settleKnockOutsSQL settles the creatures a melee attack knocked out
// (srd521.KnockOutRecord). Their Short Rest finishes an hour after it started,
// unless it was interrupted. The finished rest, or any regained Hit Point, ends
// the knock-out's Unconscious condition and nothing else: the creature stays
// Prone. Such a creature is at 1 Hit Point, so more means it regained some;
// healing does not interrupt the rest. A dead creature keeps no record.
const settleKnockOutsSQL = `
WITH now AS (
  SELECT COALESCE((SELECT (t.day-1)::bigint*86400 + t.hour*3600 + t.minute*60 + t.second FROM campaign_time t WHERE t.campaign_id = $1), 28800) AS s
), held AS (
  SELECT n.id, n.properties->'srd521_knock_out' AS record,
         COALESCE(n.hp, 0) <= 0 OR NOT n.alive AS dead,
         COALESCE(n.hp, 0) > 1 AS healed,
         n.properties#>>'{srd521_knock_out,rest}' = 'resting' AND (n.properties#>>'{srd521_knock_out,started_at}')::bigint + 3600 <= now.s AS rested,
         n.properties->'srd521_knock_out' ? 'ended' AS ended
  FROM npcs n CROSS JOIN now
  WHERE n.campaign_id = $1 AND n.properties ? 'srd521_knock_out'
), due AS (
  SELECT h.*, (SELECT COALESCE(jsonb_agg(i.value ORDER BY i.n), '[]'::jsonb)
               FROM npcs n, jsonb_array_elements(COALESCE(n.properties#>'{srd521_conditions,instances}', '[]'::jsonb)) WITH ORDINALITY i(value, n)
               WHERE n.id = h.id AND i.value->>'id' <> h.record->>'instance_id') AS instances
  FROM held h WHERE h.dead OR h.rested OR h.healed AND NOT h.ended
)
UPDATE npcs n
SET properties = CASE WHEN d.dead THEN n.properties - 'srd521_knock_out'
        ELSE jsonb_set(n.properties, '{srd521_knock_out}', d.record
          || CASE WHEN d.rested THEN '{"rest":"finished"}'::jsonb ELSE '{}'::jsonb END
          || CASE WHEN d.ended THEN '{}'::jsonb WHEN d.healed THEN '{"ended":"healing"}'::jsonb ELSE '{"ended":"rest"}'::jsonb END) END
      || CASE WHEN n.properties ? 'srd521_conditions'
         THEN jsonb_build_object('srd521_conditions', (n.properties->'srd521_conditions') || jsonb_build_object('instances', d.instances))
         ELSE '{}'::jsonb END,
    updated_at = clock_timestamp()
FROM due d
WHERE n.id = d.id AND n.campaign_id = $1
`

// SettleKnockOuts ends the knock-outs that a finished Short Rest or regained Hit
// Points have ended by now.
func SettleKnockOuts(ctx context.Context, database DBTX, campaignID uuid.UUID) error {
	_, err := database.Exec(ctx, settleKnockOutsSQL, ToPgUUID(campaignID))
	return err
}

// LockCampaignForClock takes the campaign row lock that AdvanceCampaignTime
// takes. A legacy writer that changes a character row and then advances the
// clock in one transaction calls it first, so it locks the campaign before the
// character, the order the SRD rules actions use.
func LockCampaignForClock(ctx context.Context, database DBTX, campaignID uuid.UUID) error {
	var locked bool
	if err := database.QueryRow(ctx, `SELECT true FROM campaigns WHERE id = $1 FOR NO KEY UPDATE`, ToPgUUID(campaignID)).Scan(&locked); err != nil {
		return fmt.Errorf("lock campaign: %w", err)
	}
	return nil
}

// ExpireDraconicManifestations removes the exact source creature from play
// when the authoritative clock, that cast's Concentration, or a one-minute
// Dragon Companion record ends. It leaves the action's NPC identity available
// for old receipts, not as a live target.
func ExpireDraconicManifestations(ctx context.Context, database DBTX, campaign uuid.UUID) error {
	_, err := database.Exec(ctx, `WITH clock AS (
 SELECT COALESCE((SELECT (t.day-1)::bigint*86400+t.hour*3600+t.minute*60+t.second FROM campaign_time t WHERE t.campaign_id=$1),28800) AS seconds
 )
 UPDATE npcs n SET alive=false,hp=0,location_id=NULL,properties=n.properties-'srd521_death',updated_at=clock_timestamp()
 FROM clock
 WHERE n.campaign_id=$1 AND (n.alive OR n.location_id IS NOT NULL) AND n.properties ? 'srd521_draconic_spirit' AND (
 n.hp<=0 OR
 n.properties#>'{srd521_draconic_spirit,expires_at}' <= to_jsonb(clock.seconds) OR NOT EXISTS (
 SELECT 1 FROM player_characters p WHERE p.campaign_id=n.campaign_id AND p.id::text=n.properties#>>'{srd521_draconic_spirit,caster_id}' AND p.hp>0 AND p.status='active'
 AND (
   (p.stats#>>'{srd521,casting,concentration,id}'=n.properties#>>'{srd521_draconic_spirit,cast_id}' AND p.stats#>>'{srd521,casting,concentration,spell}'='summon-dragon')
   OR (n.properties#>>'{srd521_draconic_spirit,non_concentrating}'='true' AND p.stats->'srd521_dragon_companions'->(n.properties#>>'{srd521_draconic_spirit,cast_id}')=n.properties->'srd521_draconic_spirit')
  )))`, ToPgUUID(campaign))
	if err != nil {
		return err
	}
	// Keep only live, non-concentrating companion records. Each object value
	// is independently authenticated against the NPC and receipt before use.
	_, err = database.Exec(ctx, `WITH clock AS (
 SELECT COALESCE((SELECT (t.day-1)::bigint*86400+t.hour*3600+t.minute*60+t.second FROM campaign_time t WHERE t.campaign_id=$1),28800) AS seconds
 ), due AS (
 SELECT p.id FROM player_characters p CROSS JOIN clock
 WHERE p.campaign_id=$1 AND EXISTS (
  SELECT 1 FROM jsonb_each(COALESCE(p.stats->'srd521_dragon_companions','{}'::jsonb)) entry
  WHERE (entry.value->>'expires_at')::bigint<=clock.seconds
 )
 ), kept AS (
 SELECT p.id, jsonb_object_agg(entry.key,entry.value) FILTER (WHERE (entry.value->>'expires_at')::bigint>clock.seconds) AS companions
 FROM player_characters p JOIN due ON due.id=p.id CROSS JOIN clock CROSS JOIN LATERAL jsonb_each(COALESCE(p.stats->'srd521_dragon_companions','{}'::jsonb)) entry
 GROUP BY p.id
 )
 UPDATE player_characters p SET stats=CASE WHEN kept.companions IS NULL THEN p.stats-'srd521_dragon_companions' ELSE jsonb_set(p.stats,'{srd521_dragon_companions}',kept.companions) END,updated_at=clock_timestamp()
 FROM kept WHERE p.id=kept.id AND p.campaign_id=$1`, ToPgUUID(campaign))
	return err
}

// GoneSummon is a creature that its spell no longer keeps: an object that Animate Objects
// no longer animates, a giant insect, or a Phantom Steed. Damage is what was left when an
// object dropped to 0 Hit Points: it carries over to the object. FadesAt is not 0 for a
// steed that is still there: it starts to fade, and is gone at that campaign second.
type GoneSummon struct {
	ID      uuid.UUID
	Name    string
	Source  string
	Damage  int
	FadesAt int
}

const (
	// A Phantom Steed ends its spell when it takes any damage.
	endHurtSteedsSQL = `
WITH kept AS (
  SELECT c.id, (
    SELECT jsonb_agg(m ORDER BY i) FROM jsonb_array_elements(c.stats->'srd521_story_magic') WITH ORDINALITY AS e(m, i)
    WHERE m->>'spell' <> 'phantom-steed' OR NOT EXISTS (
      SELECT 1 FROM npcs n WHERE n.campaign_id = $1 AND n.properties#>>'{srd521_summon,source}' = 'phantom-steed'
        AND n.properties#>>'{srd521_summon,cast_id}' = m->>'cast_id' AND (NOT n.alive OR n.hp < (n.properties#>>'{srd521_summon,max_hp}')::int))) AS magic
  FROM player_characters c
  WHERE c.campaign_id = $1 AND c.stats->'srd521_story_magic' @> '[{"spell": "phantom-steed"}]'
)
UPDATE player_characters c
SET stats = CASE WHEN k.magic IS NULL THEN c.stats - 'srd521_story_magic' ELSE jsonb_set(c.stats, '{srd521_story_magic}', k.magic) END,
    updated_at = clock_timestamp()
FROM kept k
WHERE c.id = k.id AND k.magic IS DISTINCT FROM c.stats->'srd521_story_magic'`

	// A steed whose spell is over fades for a minute (srd521.PhantomFadeSeconds), from the
	// second the spell ended.
	fadeSteedsSQL = `
UPDATE npcs n
SET properties = jsonb_set(n.properties, '{srd521_summon}', n.properties->'srd521_summon' || jsonb_build_object('fading', true,
      'controlled_until', LEAST((n.properties#>>'{srd521_summon,controlled_until}')::bigint, $2::bigint + 60))),
    updated_at = clock_timestamp()
WHERE n.campaign_id = $1 AND n.alive AND n.hp > 0 AND n.properties#>>'{srd521_summon,source}' = 'phantom-steed'
  AND NOT n.properties->'srd521_summon' ? 'fading' AND NOT EXISTS (
    SELECT 1 FROM player_characters c, jsonb_array_elements(c.stats->'srd521_story_magic') m
    WHERE c.campaign_id = $1 AND c.stats->'srd521_story_magic' @> '[{"spell": "phantom-steed"}]'
      AND m->>'cast_id' = n.properties#>>'{srd521_summon,cast_id}' AND COALESCE((m->>'until')::bigint > $2, true))
RETURNING n.id, n.name, 'phantom-steed', 0, (n.properties#>>'{srd521_summon,controlled_until}')::int`
)

// settleFleetingSQL turns the objects Animate Objects animated back into ordinary ones, and
// takes giant insects away: those at 0 Hit Points, and all of a cast whose time or
// Concentration is over. A Phantom Steed has no Concentration to keep it. The row stays, out of every scene, so old receipts can
// name it; srd521_reverted_object marks it (srd521.RevertedObjectKey), and no
// character list shows it again.
const settleFleetingSQL = `
WITH due AS (
  SELECT n.id, n.properties#>>'{srd521_summon,source}' AS source FROM npcs n
  WHERE n.campaign_id = $1 AND n.properties#>>'{srd521_summon,source}' IN ('animate-objects', 'giant-insect', 'phantom-steed') AND (
    NOT n.alive OR n.hp <= 0 OR (n.properties#>>'{srd521_summon,controlled_until}')::bigint <= $2
    OR n.properties#>>'{srd521_summon,source}' <> 'phantom-steed' AND NOT EXISTS (
      SELECT 1 FROM player_characters p
      WHERE p.campaign_id = n.campaign_id AND p.id::text = n.properties#>>'{srd521_summon,caster_id}' AND p.status = 'active' AND p.hp > 0
        AND p.stats#>>'{srd521,casting,concentration,id}' = n.properties#>>'{srd521_summon,cast_id}'))
  ORDER BY n.id FOR UPDATE
)
UPDATE npcs n
SET alive = false, hp = 0, location_id = NULL,
    properties = '{"srd521_reverted_object":{}}'::jsonb || (n.properties - 'srd521_summon' - 'srd521_target' - 'srd521_death' - 'srd521_conditions'),
    updated_at = clock_timestamp()
FROM due d
WHERE n.id = d.id AND n.campaign_id = $1
RETURNING n.id, n.name, d.source, COALESCE((n.properties#>>'{srd521_reverted_object,damage}')::int, 0), 0
`

// SettleFleeting ends Animate Objects, Giant Insect and Phantom Steed on every creature they
// no longer keep at campaign second now, and returns them by name. A steed fades first.
func SettleFleeting(ctx context.Context, database DBTX, campaignID uuid.UUID, now int) ([]GoneSummon, error) {
	if _, err := database.Exec(ctx, endHurtSteedsSQL, ToPgUUID(campaignID)); err != nil {
		return nil, err
	}
	var gone []GoneSummon
	for _, sql := range []string{fadeSteedsSQL, settleFleetingSQL} {
		rows, err := database.Query(ctx, sql, ToPgUUID(campaignID), now)
		if err != nil {
			return nil, err
		}
		found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[GoneSummon])
		if err != nil {
			return nil, err
		}
		// One whose minute is over too is only gone.
		gone = slices.DeleteFunc(gone, func(g GoneSummon) bool {
			return slices.ContainsFunc(found, func(o GoneSummon) bool { return o.ID == g.ID })
		})
		gone = append(gone, found...)
	}
	slices.SortFunc(gone, func(a, b GoneSummon) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.ID.String(), b.ID.String()))
	})
	return gone, nil
}

// ExpireCastingEffects runs in the same transaction as spell replacement,
// dismissal, concentration loss or clock advancement. When the last Fly ends,
// promote the ruled landing to the existing fall/Feather Fall reaction flow.
// A second caster can sustain flight, and so can a Potion of Flying, Gaseous Form, Wind Walk,
// a flying item or a Dragonborn's own Draconic Flight. Manifested Dragon Wings can stop a fall,
// Winged Boots whose hour is over land their wearer, and a Wind Walk that is over lets a cloud
// sink 600 feet first.
func ExpireCastingEffects(ctx context.Context, database DBTX, campaign uuid.UUID) error {
	if _, err := SettleQuelled(ctx, database, campaign); err != nil {
		return err
	}
	if err := ExpireDraconicManifestations(ctx, database, campaign); err != nil {
		return err
	}
	var now int
	if err := database.QueryRow(ctx, `SELECT COALESCE((SELECT (t.day-1)::bigint*86400+t.hour*3600+t.minute*60+t.second FROM campaign_time t WHERE t.campaign_id=$1),28800)`, ToPgUUID(campaign)).Scan(&now); err != nil {
		return err
	}
	if _, err := SettleFleeting(ctx, database, campaign, now); err != nil {
		return err
	}
	if _, err := SettlePolymorphs(ctx, database, campaign, now); err != nil {
		return err
	}
	if err := SettleWindWalks(ctx, database, campaign, now); err != nil {
		return err
	}
	_, err := database.Exec(ctx, `WITH clock AS (
 SELECT COALESCE((SELECT (t.day-1)::bigint*86400+t.hour*3600+t.minute*60+t.second FROM campaign_time t WHERE t.campaign_id=$1),28800) AS seconds
 )
 UPDATE player_characters p SET stats=(p.stats-'srd521_fly_landing') ||
 CASE WHEN (p.stats#>>'{srd521,features,dragon_wings_until}')::bigint>clock.seconds OR p.stats#>'{srd521_fly_landing,gentle}' IS NOT NULL
 THEN '{}'::jsonb ELSE jsonb_build_object('srd521_fall',(p.stats->'srd521_fly_landing')-'sunk'||jsonb_build_object('height_feet',(p.stats#>>'{srd521_fly_landing,height_feet}')::int-COALESCE((p.stats#>>'{srd521_fly_landing,sunk}')::int,0))) END,updated_at=clock_timestamp()
 FROM clock
 WHERE p.campaign_id=$1 AND p.stats ? 'srd521_fly_landing' AND NOT p.stats ? 'srd521_fall'
 AND COALESCE((p.stats#>>'{srd521,species,flight_until}')::bigint,0)<=clock.seconds
 AND NOT COALESCE((SELECT `+windWalkCloudSQL+` FROM (SELECT p.stats->'srd521_wind_walk' AS w, clock.seconds AS s) walk),false)
 AND NOT EXISTS (
 SELECT 1 FROM jsonb_array_elements(COALESCE(p.stats->'srd521_potions','[]'::jsonb)) e
 WHERE e->>'spell' IN ('fly','gaseous-form') AND (e->>'started_at')::bigint<=clock.seconds AND (e->>'expires_at')::bigint>clock.seconds)
 AND NOT EXISTS (
 SELECT 1 FROM player_characters c WHERE c.campaign_id=p.campaign_id AND c.status='active' AND c.hp>0
 AND c.stats#>>'{srd521,casting,concentration,spell}' IN ('fly','gaseous-form')
 AND c.stats#>'{srd521,casting,concentration,recipient_ids}' ? p.id::text AND NOT p.stats ? 'srd521_quelled'
 AND (c.stats#>>'{srd521,casting,concentration,started_at}')::bigint<=clock.seconds
 AND (c.stats#>>'{srd521,casting,concentration,expires_at}')::bigint>clock.seconds)`, ToPgUUID(campaign))
	if err != nil {
		return err
	}
	// Something else still holds these characters up, so their next landing is an
	// ordinary one.
	_, err = database.Exec(ctx, `UPDATE player_characters SET stats=stats #- '{srd521_fly_landing,gentle}' #- '{srd521_fly_landing,sunk}',updated_at=clock_timestamp() WHERE campaign_id=$1 AND stats->'srd521_fly_landing' ?| ARRAY['gentle','sunk']`, ToPgUUID(campaign))
	return err
}
