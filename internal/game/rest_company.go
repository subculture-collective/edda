package game

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// RestingCreature is a creature that slept where a character finished a Long
// Rest.
type RestingCreature struct {
	ID   uuid.UUID
	Name string
	// Heals says that the rest gives it back all its Hit Points, MaxHP, and ends what
	// lowers that maximum.
	Heals bool
	MaxHP int
	// Uses says that the rest gives it back the daily uses it spent.
	Uses bool
	// Known says that the story has shown the character this creature.
	Known bool
}

// RestingCompany lists the living creatures at the character's location that a
// Long Rest helps. It heals those that have lost Hit Points or have a lowered
// maximum, when Edda knows their stat block from the last fight, the caster's
// company ruling or the spell that called them, and it gives back spent daily uses.
// A simulacrum heals only by being repaired, one under the curse of a Rotting Fist
// not at all, and a creature at 0 Hit Points can't start a rest. It locks each row.
func RestingCompany(ctx context.Context, db statedb.DBTX, campaign, character uuid.UUID) ([]RestingCreature, error) {
	// knownCreature reads the character as $3.
	rows, err := db.Query(ctx, `SELECT n.id,n.name,n.hp,COALESCE(n.properties,'{}'::jsonb),COALESCE(a.stat_block,''),COALESCE(p.stats->'`+companyKey+`'->'creatures'->(n.id::text)->>'stat_block',''),`+knownCreature+`
		FROM npcs n JOIN player_characters p ON p.id=$3 AND p.campaign_id=n.campaign_id
		LEFT JOIN srd521_bandit_admissions a ON a.campaign_id=n.campaign_id AND a.npc_id=n.id AND a.actor_id=p.id AND a.admitted
		WHERE n.campaign_id=$1 AND n.location_id=p.current_location_id AND n.alive AND n.hp>$2 ORDER BY n.name,n.id FOR UPDATE OF n`, campaign, 0, character)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RestingCreature
	for rows.Next() {
		var c RestingCreature
		var hp int
		var properties []byte
		var fought, ruled string
		if err := rows.Scan(&c.ID, &c.Name, &hp, &properties, &fought, &ruled, &c.Known); err != nil {
			return nil, err
		}
		var stored map[string]json.RawMessage
		if err := json.Unmarshal(properties, &stored); err != nil {
			return nil, err
		}
		c.Uses = srd521.SpentDailyUses(stored)
		full, err := fullHitPoints(properties, fought, ruled)
		if err != nil {
			return nil, err
		}
		reduced, err := srd521.DecodeHPMaxReductions(properties)
		if err != nil {
			return nil, err
		}
		if !srd521.IsRotting(properties) && (hp < full || full > 0 && len(reduced) > 0) {
			c.Heals, c.MaxHP = true, max(hp, full)
		}
		if c.Heals || c.Uses {
			out = append(out, c)
		}
	}
	return out, rows.Err()
}

// CreatureMaximum is the Hit Point maximum of a creature that isn't a character, less
// what lowers it, or 0 when Edda doesn't know it.
func CreatureMaximum(ctx context.Context, db statedb.DBTX, campaign, id uuid.UUID) (int, error) {
	var properties []byte
	var fought, ruled string
	if err := db.QueryRow(ctx, `SELECT COALESCE(n.properties,'{}'::jsonb),
		COALESCE((SELECT a.stat_block FROM srd521_bandit_admissions a WHERE a.campaign_id=n.campaign_id AND a.npc_id=n.id AND a.admitted ORDER BY a.actor_id LIMIT 1),''),
		COALESCE((SELECT p.stats->'`+companyKey+`'->'creatures'->(n.id::text)->>'stat_block' FROM player_characters p WHERE p.campaign_id=n.campaign_id AND p.stats->'`+companyKey+`'->'creatures' ? n.id::text ORDER BY p.id LIMIT 1),'')
		FROM npcs n WHERE n.id=$1 AND n.campaign_id=$2`, id, campaign).Scan(&properties, &fought, &ruled); err != nil {
		return 0, err
	}
	full, err := fullHitPoints(properties, fought, ruled)
	if err != nil || full == 0 {
		return 0, err
	}
	reduced, err := srd521.DecodeHPMaxReductions(properties)
	if err != nil {
		return 0, err
	}
	for _, r := range reduced {
		full -= r.Amount
	}
	return max(1, full), nil
}

// fullHitPoints returns a creature's Hit Point maximum, or 0 when Edda doesn't
// know it or a rest can't heal the creature.
func fullHitPoints(properties []byte, slugs ...string) (int, error) {
	var stored map[string]json.RawMessage
	if err := json.Unmarshal(properties, &stored); err != nil {
		return 0, err
	}
	if raw := stored[srd521.SummonKey]; len(raw) > 0 {
		summon, err := srd521.DecodeSummon(raw)
		if err != nil {
			return 0, err
		}
		if summon.Copied() || summon.Phantom() {
			return 0, nil
		}
		record, err := summon.Record()
		return record.HP.Average, err
	}
	for _, slug := range slugs {
		if slug != "" {
			return RuledFoeHP(slug)
		}
	}
	return 0, nil
}

// RestNote names the creatures the character knows that a Long Rest healed.
func RestNote(company []RestingCreature) string {
	var names []string
	for _, c := range company {
		if c.Heals && c.Known {
			names = append(names, c.Name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return " The night's rest heals " + joinNames(names) + " too."
}

// spentUses names the daily uses that a creature's own properties say it has spent and
// not yet recovered.
func spentUses(stored map[string]json.RawMessage, now int) (out []string) {
	for _, use := range []struct{ key, name string }{{srd521.ScareKey, srd521.FoeTacticScare}, {srd521.InkKey, srd521.InkCloud}, {srd521.DivineAidKey, srd521.FoeHealingWord}} {
		if srd521.CreatureUseSpent(stored[use.key], stored[srd521.CreatureLongRestKey], now) {
			out = append(out, use.name)
		}
	}
	return out
}
