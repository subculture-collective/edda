package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const BefuddlementKey = "srd521_befuddlement"
const BefuddlementProfile = "befuddlement-npc-v1"

// BefuddlementEffect says that a creature failed its save against Befuddlement:
// it can't cast spells or take the Magic action. The saves it repeats every 30 days
// are rolled with the casting, and EndsAt is the campaign second at which one
// succeeds, or 0 when none does.
type BefuddlementEffect struct {
	Profile  string    `json:"profile"`
	CastID   uuid.UUID `json:"cast_id"`
	CasterID uuid.UUID `json:"caster_id"`
	TargetID uuid.UUID `json:"target_id"`
	EndsAt   int       `json:"ends_at,omitempty"`
}

// castingFoe reports a foe that would cast a spell on its turn.
func castingFoe(foe *srd521.FoeStatBlock, tactic string) bool {
	return foe != nil && (foe.Slug == srd521.FoeCultistFanatic || foe.Slug == srd521.FoePriestAcolyte || foe.MissileLevel() > 0 || tactic == srd521.FoeTacticInvisibility)
}

// decodeBefuddlement reads the record of a Befuddlement on a creature, live or not.
func decodeBefuddlement(raw []byte, target uuid.UUID) (*BefuddlementEffect, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var e BefuddlementEffect
	if !exactFieldsWith(raw, []string{"profile", "cast_id", "caster_id", "target_id"}, "ends_at") || json.Unmarshal(raw, &e) != nil || e.Profile != BefuddlementProfile || e.CastID == uuid.Nil || e.CasterID == uuid.Nil || e.TargetID != target || e.CasterID == target || e.EndsAt < 0 {
		return nil, errors.New("The creature's saved Magic restriction needs a GM ruling.")
	}
	return &e, nil
}

// befuddled reads the live Befuddlement in a creature's properties.
func befuddled(properties []byte, target uuid.UUID, now int) (*BefuddlementEffect, error) {
	var stored map[string]json.RawMessage
	if err := json.Unmarshal(properties, &stored); err != nil {
		return nil, err
	}
	e, err := decodeBefuddlement(stored[BefuddlementKey], target)
	if err != nil || e == nil || e.EndsAt > 0 && now >= e.EndsAt {
		return nil, err
	}
	return e, nil
}

// SyncBefuddlement marks the creatures of a fight that Befuddlement keeps from
// casting. The creature's own record says so, and the encounter saves nothing of it.
func SyncBefuddlement(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, e *combat.Encounter, lock bool) error {
	if e == nil || e.Status != "active" {
		return nil
	}
	ids := []uuid.UUID{}
	for i := range e.Actors {
		e.Actors[i].BefuddlementCast = ""
		if !e.Actors[i].Player {
			ids = append(ids, e.Actors[i].ID)
		}
	}
	held, err := readBefuddled(ctx, db, campaign, ids, lock)
	if err != nil || len(held) == 0 {
		return err
	}
	now, err := ReadSpellClock(ctx, db, campaign)
	if err != nil {
		return err
	}
	for i := range e.Actors {
		a := &e.Actors[i]
		properties, ok := held[a.ID]
		if !ok || a.Player {
			continue
		}
		effect, err := befuddled(properties, a.ID, now)
		if err != nil {
			return err
		}
		if effect != nil {
			a.BefuddlementCast = effect.CastID.String()
		}
	}
	return nil
}

// readBefuddled reads the properties of the creatures among ids that carry a
// Befuddlement, live or not.
func readBefuddled(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, ids []uuid.UUID, lock bool) (map[uuid.UUID][]byte, error) {
	query := `SELECT id,properties FROM npcs WHERE campaign_id=$1 AND id=ANY($2) AND properties ? $3 ORDER BY id`
	if lock {
		query += " FOR UPDATE"
	}
	rows, err := db.Query(ctx, query, campaign, ids, BefuddlementKey)
	if err != nil {
		return nil, fmt.Errorf("read who is befuddled: %w", err)
	}
	defer rows.Close()
	out := map[uuid.UUID][]byte{}
	for rows.Next() {
		var id uuid.UUID
		var properties []byte
		if err := rows.Scan(&id, &properties); err != nil {
			return nil, err
		}
		out[id] = properties
	}
	return out, rows.Err()
}

// befuddledLine tells the storyteller what a creature the character befuddled
// can't do, or is "".
func befuddledLine(properties []byte, id, caster uuid.UUID, name string, now int) string {
	effect, err := befuddled(properties, id, now)
	if err != nil || effect == nil || effect.CasterID != caster {
		return ""
	}
	return "has blasted the mind of " + name + " with Befuddlement. " + name + " can't cast spells or take the Magic action until Greater Restoration, Heal or Wish ends it, or the creature shakes it off"
}

// BefuddlementRevision privately binds a prepared action to who is befuddled now,
// without disclosing a hidden creature in the preview.
func BefuddlementRevision(e *combat.Encounter) []string {
	var ids []string
	if e != nil {
		for _, a := range e.Actors {
			if a.BefuddlementCast != "" {
				ids = append(ids, a.ID.String()+":"+a.BefuddlementCast)
			}
		}
	}
	return ids
}

// Befuddled reports a creature that a live Befuddlement keeps from casting.
func Befuddled(ctx context.Context, db statedb.DBTX, campaign, id uuid.UUID, now int) (bool, error) {
	held, err := readBefuddled(ctx, db, campaign, []uuid.UUID{id}, true)
	if err != nil || held[id] == nil {
		return false, err
	}
	effect, err := befuddled(held[id], id, now)
	return effect != nil, err
}
