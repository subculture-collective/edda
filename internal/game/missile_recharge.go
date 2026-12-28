package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const MissileDawnTool = "gm_missile_wand_dawn"

// MissileDawn is the most recent campaign-owner ruling for this one item
// source. At is a future event in campaign seconds, never a clock update.
type MissileDawn struct {
	ID           uuid.UUID `json:"id"`
	PlaneHasDawn bool      `json:"plane_has_dawn"`
	At           int       `json:"at,omitempty"`
}

func (r MissileDawn) Events(before, after int) []srd521.WandRechargeEvent {
	var events []srd521.WandRechargeEvent
	if r.PlaneHasDawn {
		for _, id := range srd521.DawnEvents(before, after) {
			events = append(events, srd521.WandRechargeEvent{ID: id, Kind: srd521.RechargeDawn})
		}
	} else if r.ID != uuid.Nil && r.At > before && r.At <= after {
		events = append(events, srd521.WandRechargeEvent{ID: "gm:" + r.ID.String(), Kind: srd521.RechargeGM})
	}
	return events
}

// EventsFor are the times at which the item regains what it holds: each dawn, or for a Robe
// of Stars each dusk.
func (r MissileDawn) EventsFor(item string, before, after int) []srd521.WandRechargeEvent {
	if r.PlaneHasDawn && srd521.AtDusk(item) {
		before, after = before+srd521.DuskShift, after+srd521.DuskShift
	}
	return r.Events(before, after)
}

type MissileClock struct {
	Before int
	Ruling MissileDawn
}

// ClockItems are the ids and the catalogue identities of the items that change
// as campaign time passes.
func ClockItems() (ids, identities []string) {
	ids = srd521.ClockItems()
	for _, id := range ids {
		identities = append(identities, srd521.EquipmentIdentityForSlug(id))
	}
	return ids, identities
}

// bindMissileClock binds the clock and the campaign's affected items to
// the original preview. A clock change is campaign-wide, like #1148.
// Do not expose the inventory or the unpublished ruling in the preview.
func bindMissileClock(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, a *StoredAction, lock bool) error {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	ids, identities := ClockItems()
	rows, err := db.Query(ctx, `SELECT id,player_character_id,properties FROM items WHERE campaign_id=$1 AND player_character_id IS NOT NULL AND quantity=1 AND (properties->>'srd521_id'=ANY($2) OR properties->>'srd521_item'=ANY($3)) ORDER BY id`+suffix, campaign, ids, identities)
	if err != nil {
		return err
	}
	defer rows.Close()
	var state []any
	for rows.Next() {
		var id, owner uuid.UUID
		var p []byte
		if err := rows.Scan(&id, &owner, &p); err != nil {
			return err
		}
		state = append(state, id, owner, string(p))
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if len(state) == 0 {
		return nil
	}
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT COALESCE((SELECT tool_calls->0->'Arguments' FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'=$2 ORDER BY turn_number DESC LIMIT 1),'{"plane_has_dawn":true}'::jsonb)`, campaign, MissileDawnTool).Scan(&raw); err != nil {
		return err
	}
	c := &MissileClock{}
	if err := json.Unmarshal(raw, &c.Ruling); err != nil {
		return err
	}
	if c.Before, err = ReadSpellClock(ctx, db, campaign); err != nil {
		return err
	}
	encoded, err := json.Marshal([]any{a.Preview.ExpectedRevision, srd521.MissileWandSource, c, state})
	if err != nil {
		return err
	}
	a.Preview.ExpectedRevision += fmt.Sprintf(":%x", sha256.Sum256(encoded))
	a.MissileClock = c
	return nil
}
