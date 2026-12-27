package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// FaithEffect is one durable cast and its independent recipient link. Only the
// selected effect is needed to derive AC; suppressed casts retain their clocks.
type FaithEffect struct {
	ID          uuid.UUID
	CasterID    uuid.UUID
	RecipientID uuid.UUID
	StartedAt   int
	ExpiresAt   int
}

// ReadFaithEffect chooses the latest live fixed +2 effect by persisted cast order.
// The campaign lock serializes confirmations, including casts in the same second.
func ReadFaithEffect(ctx context.Context, database statedb.DBTX, campaign, recipient uuid.UUID, now int) (*FaithEffect, error) {
	rows, err := database.Query(ctx, `SELECT c.id,c.caster_id,r.recipient_id,c.started_at,c.expires_at FROM concentration_casts c JOIN concentration_recipients r ON r.cast_id=c.id JOIN player_characters p ON p.id=c.caster_id AND p.campaign_id=c.campaign_id WHERE c.campaign_id=$1 AND r.recipient_id=$2 AND c.spell='shield-of-faith' AND c.started_at<=$3 AND c.expires_at>$3 AND p.hp>0 AND p.status='active' AND p.stats#>>'{srd521,casting,concentration,id}'=c.id::text AND COALESCE(p.stats#>>'{srd521,casting,concentration,spell}','shield-of-faith')='shield-of-faith'`+outsideAntimagic("$2")+` ORDER BY c.cast_order DESC LIMIT 1`, campaign, recipient, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		rows.Close()
		return storedFaith(ctx, database, campaign, recipient, now)
	}
	var e FaithEffect
	if err := rows.Scan(&e.ID, &e.CasterID, &e.RecipientID, &e.StartedAt, &e.ExpiresAt); err != nil {
		return nil, err
	}
	return &e, rows.Err()
}

// storedFaith is the Shield of Faith that a glyph of the character's own gave it, or nil.
func storedFaith(ctx context.Context, database statedb.DBTX, campaign, recipient uuid.UUID, now int) (*FaithEffect, error) {
	live, err := ReadPotions(ctx, database, campaign, recipient, now)
	if err != nil {
		return nil, err
	}
	for _, p := range live {
		if p.Spell == srd521.ShieldOfFaithSpell {
			id, err := uuid.Parse(p.ID)
			return &FaithEffect{ID: id, CasterID: recipient, RecipientID: recipient, StartedAt: p.StartedAt, ExpiresAt: p.ExpiresAt}, err
		}
	}
	return nil, nil
}

// ApplyFaithAC replaces only the named spell term, preserving ordinary equipment
// and every other derivation. Legacy self-only saves remain readable.
func ApplyFaithAC(ctx context.Context, database statedb.DBTX, campaign, actor uuid.UUID, now int, sheet *srd521.CharacterSheet) error {
	e, err := ReadFaithEffect(ctx, database, campaign, actor, now)
	if err != nil {
		return err
	}
	ac := sheet.Defenses["armor-class"]
	ac.Derivation = append([]srd521.Term(nil), ac.Derivation...)
	terms := ac.Derivation[:0]
	for _, t := range ac.Derivation {
		if t.Label == "Shield of Faith" {
			ac.Value -= t.Value
		} else {
			terms = append(terms, t)
		}
	}
	ac.Derivation = terms
	legacy := sheet.Concentration
	if legacy != nil && legacy.ExpiresAt <= now {
		sheet.Concentration = nil
	}
	if e != nil || (legacy != nil && legacy.Spell == "shield-of-faith" && legacy.RecipientID == "" && legacy.StartedAt <= now && legacy.ExpiresAt > now) {
		ac.Value += 2
		// Keep the source-derived term shape owned by the rules package.
		ac.Derivation = append(ac.Derivation, srd521.FaithACTerm())
	}
	sheet.Defenses["armor-class"] = ac
	// Every place that applies Shield of Faith also needs Warding Bond and
	// Aura of Life.
	if err := ApplyWardingBond(ctx, database, campaign, actor, now, sheet); err != nil {
		return err
	}
	if err := ApplyAuraOfLife(ctx, database, campaign, actor, now, sheet); err != nil {
		return err
	}
	// Barkskin's floor comes last, over every other bonus.
	return ApplyRangerSpellEffects(ctx, database, campaign, actor, now, sheet)
}

// faithTargets offers whom a class's Shield of Faith can surround: the caster, and
// within range the characters and creatures no wall stands before. In a fight that
// is the caster's own side.
func faithTargets(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, self CohortTarget, rangeFeet int, lock bool) ([]CohortTarget, error) {
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		return fightSide(encounter, self, rangeFeet), nil
	}
	needs := cohortNeeds{rangeFeet: rangeFeet}
	party, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	return append(append([]CohortTarget{self}, living(party)...), creatures...), nil
}

func prepareFaithTargets(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, lock bool) (*StoredAction, error) {
	if pc.UserID != campaign.CreatedBy {
		result.Preview.Available = false
		result.Preview.Reason = "Shield of Faith requires an owned same-campaign caster."
		return result, nil
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	if envelope.Build.Casting == nil {
		return result, nil
	}
	if !envelope.Build.Casting.IsolatedRecipientEffects {
		return preparePublicFaithTargets(ctx, database, campaign, pc, result, lock)
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := database.Query(ctx, `SELECT n.id,n.name,n.hp,n.updated_at,n.properties->'srd521_faith' FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND n.hp>0 AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved)) ORDER BY n.id`+locking, campaign.ID, pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var target HealingTarget
		var raw []byte
		if err := rows.Scan(&target.ID, &target.Name, &target.HP, &target.UpdatedAt, &raw); err != nil {
			return nil, err
		}
		space, ok := recipientSpace(raw, "shield-of-faith-isolated-v1", pc.ID, pc.CurrentLocationID, 60)
		if !ok {
			continue
		}
		target.Space = space
		result.HealingTargets = append(result.HealingTargets, target)
		result.Preview.Targets = append(result.Preview.Targets, ActionTarget{ID: target.ID, Label: target.Name + " (Shield of Faith; known creature)", DistanceFeet: space.DistanceFeet, ReachFeet: 60})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	data, err := json.Marshal([]any{result.Preview.ExpectedRevision, result.HealingTargets})
	if err != nil {
		return nil, err
	}
	result.Preview.ExpectedRevision = fmt.Sprintf("faith-v1:%x", sha256.Sum256(data))
	result.Preview.Options = []string{"Shield of Faith; self or one known creature within 60 feet and clear path; Bonus Action; V/S and noncostly Holy Symbol focus; one level 1 slot; concentration up to 600 seconds. Equal +2 AC applies once; latest confirmed cast wins, including casts in the same second. Ending costs no action or refund."}
	return result, nil
}

// faithRevision fingerprints and, at confirmation, locks all participating
// casters, cast identities and recipient links in deterministic order. The
// campaign row lock serializes confirmations from independent engine instances.
func faithRevision(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, lock bool) (string, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	parts := []json.RawMessage{}
	for _, query := range []string{
		`SELECT to_jsonb(p) FROM player_characters p WHERE campaign_id=$1 ORDER BY id`,
		`SELECT to_jsonb(c) FROM concentration_casts c WHERE campaign_id=$1 ORDER BY id`,
		`SELECT to_jsonb(r) FROM concentration_recipients r WHERE cast_id IN (SELECT id FROM concentration_casts WHERE campaign_id=$1) ORDER BY cast_id,recipient_id`,
	} {
		rows, err := database.Query(ctx, query+suffix, campaign)
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				rows.Close()
				return "", err
			}
			parts = append(parts, raw)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return "", err
		}
	}
	data, err := json.Marshal(parts)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(data)), nil
}
