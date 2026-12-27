package game

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// RestingCreature is a creature that slept where a character finished a Long
// Rest. MaxHP is its full Hit Point maximum.
type RestingCreature struct {
	ID    uuid.UUID
	Name  string
	MaxHP int
	// Known says that the story has shown the character this creature.
	Known bool
}

// RestingCompany lists the living creatures at the character's location that a
// Long Rest heals: they have lost Hit Points or have a lowered maximum, and Edda
// knows their stat block from the last fight, the caster's company ruling or the
// spell that called them. A simulacrum heals only by being repaired, and a
// creature at 0 Hit Points can't start a rest. It locks each row.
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
		full, err := fullHitPoints(properties, fought, ruled)
		if err != nil {
			return nil, err
		}
		reduced, err := srd521.DecodeHPMaxReductions(properties)
		if err != nil {
			return nil, err
		}
		if c.MaxHP = full; hp < full || full > 0 && len(reduced) > 0 {
			c.MaxHP = max(hp, full)
			out = append(out, c)
		}
	}
	return out, rows.Err()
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
		if c.Known {
			names = append(names, c.Name)
		}
	}
	if len(names) == 0 {
		return ""
	}
	return " The night's rest heals " + joinNames(names) + " too."
}
