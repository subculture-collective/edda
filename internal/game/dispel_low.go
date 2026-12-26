package game

import (
	"context"
	"encoding/json"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// DispelLink is a private snapshot of a live caster and recipient link. It is
// fingerprinted, never serialized into the player's preview.
type DispelLink struct {
	Caster    uuid.UUID
	Recipient uuid.UUID
	Effect    srd521.Concentration
	Linked    bool
	Observed  bool
}

func DispelLinksSupported(links []DispelLink) bool {
	return !slices.ContainsFunc(links, func(l DispelLink) bool {
		_, err := uuid.Parse(l.Effect.ID)
		if err != nil || !l.Observed || l.Effect.CastSlotLevel < 1 || l.Effect.CastSlotLevel > 9 {
			return true
		}
		switch l.Effect.Spell {
		case srd521.BlessSpell:
			return !l.Linked || !slices.Contains(l.Effect.RecipientIDs, l.Recipient.String())
		case srd521.GreaterInvisibilitySpell, srd521.StoneskinSpell, srd521.PolymorphSpell:
			return l.Effect.CastSlotLevel < 4 || !slices.Contains(l.Effect.RecipientIDs, l.Recipient.String())
		case srd521.MindSpikeSpell:
			return l.Effect.CastSlotLevel < 2 || !slices.Contains(l.Effect.RecipientIDs, l.Recipient.String())
		case "shield-of-faith":
			return !l.Linked || l.Effect.RecipientID != l.Recipient.String() && (l.Effect.RecipientID != "" || l.Recipient != l.Caster)
		default:
			return true
		}
	})
}

func prepareDispelLow(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, slot int, lock bool) (string, error) {
	needs := cohortNeeds{rangeFeet: 120}
	chars, err := readCohortCharacters(ctx, db, campaign, pc, needs, lock)
	if err != nil {
		return "", err
	}
	creatures, err := readCohortCreatures(ctx, db, campaign, pc, needs, lock)
	if err != nil {
		return "", err
	}
	plan.Targets = append([]CohortTarget{self}, living(chars)...)
	for _, t := range creatures {
		var object bool
		if err := db.QueryRow(ctx, `SELECT COALESCE(properties ? 'srd521_object',false) FROM npcs WHERE id=$1 AND campaign_id=$2`, t.ID, campaign.ID).Scan(&object); err != nil {
			return "", err
		}
		if !object {
			plan.Targets = append(plan.Targets, t)
		}
	}
	objects, err := objectsHere(ctx, db, campaign.ID, pc.CurrentLocationID)
	if err != nil {
		return "", err
	}
	plan.Targets = append(plan.Targets, objects...)
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	plan.DispelLinks = map[uuid.UUID][]DispelLink{}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF p"
	}
	script, err := readScriptDispel(ctx, db, campaign, pc, now, lock)
	if err != nil {
		return "", err
	}
	if script != nil {
		plan.Targets = append(plan.Targets, *script)
	}
	depiction, err := readDispelDepiction(ctx, db, campaign, pc, now, lock)
	if err != nil {
		return "", err
	}
	if depiction != nil {
		plan.Targets = append(plan.Targets, *depiction)
	}
	for _, target := range plan.Targets {
		if target.ScriptDispel != nil || target.DispelDepiction != nil {
			continue
		}
		rows, err := db.Query(ctx, `SELECT p.id,s.effect, r.cast_id IS NOT NULL,
			EXISTS(SELECT 1 FROM turn_attempts a JOIN session_logs h ON h.campaign_id=a.campaign_id AND h.turn_number=a.turn_number
				WHERE a.id::text=s.effect->>'id' AND a.campaign_id=p.campaign_id AND a.status='completed')
			FROM player_characters p
			CROSS JOIN LATERAL (SELECT p.stats#>'{srd521,casting,concentration}' AS effect) s
			LEFT JOIN concentration_casts c ON c.campaign_id=p.campaign_id AND c.caster_id=p.id
				AND c.id::text=s.effect->>'id' AND c.spell=s.effect->>'spell'
			LEFT JOIN concentration_recipients r ON r.cast_id=c.id AND r.recipient_id=$2
			WHERE p.campaign_id=$1 AND p.hp>0 AND p.status='active'
				AND (s.effect->>'started_at')::int<=$3 AND (s.effect->>'expires_at')::int>$3
				AND (r.cast_id IS NOT NULL OR s.effect->>'recipient_id'=$2::text OR (s.effect->'recipient_ids') ? $2::text
					OR (p.id=$2 AND s.effect->>'spell'='shield-of-faith' AND COALESCE(s.effect->>'recipient_id','')=''))
			ORDER BY p.id`+locking, campaign.ID, target.ID, now)
		if err != nil {
			return "", err
		}
		for rows.Next() {
			row := DispelLink{Recipient: target.ID}
			var raw []byte
			if err := rows.Scan(&row.Caster, &raw, &row.Linked, &row.Observed); err != nil {
				rows.Close()
				return "", err
			}
			if err := json.Unmarshal(raw, &row.Effect); err != nil {
				rows.Close()
				return "", err
			}
			plan.DispelLinks[target.ID] = append(plan.DispelLinks[target.ID], row)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return "", err
		}
	}
	return "", prepareOngoing(ctx, db, campaign, pc, plan, slot, now, lock)
}
