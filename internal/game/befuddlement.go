package game

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const BefuddlementKey = "srd521_befuddlement"
const BefuddlementProfile = "befuddlement-npc-v1"

// BefuddlementEffect is the server's actual failed-save source ledger. It is
// not a condition or the NPC's spell use. Recovery belongs to #1583.
type BefuddlementEffect struct {
	Profile  string    `json:"profile"`
	CastID   uuid.UUID `json:"cast_id"`
	CasterID uuid.UUID `json:"caster_id"`
	TargetID uuid.UUID `json:"target_id"`
}

// BefuddlementRoster lists only actual currently played NPC spellcasters.
// No metadata-only NPC magic action is invented.
func BefuddlementRoster(foe *srd521.FoeStatBlock) bool {
	return foe != nil && (foe.Slug == srd521.FoeCultistFanatic || foe.Slug == srd521.FoePriestAcolyte)
}

func decodeBefuddlement(raw []byte, target uuid.UUID) (*BefuddlementEffect, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var e BefuddlementEffect
	if !exactFields(raw, "profile", "cast_id", "caster_id", "target_id") || json.Unmarshal(raw, &e) != nil || e.Profile != BefuddlementProfile || e.CastID == uuid.Nil || e.CasterID == uuid.Nil || e.TargetID != target || e.CasterID == target {
		return nil, fmt.Errorf("The creature's saved Magic restriction needs adjudication.")
	}
	return &e, nil
}

// SyncBefuddlement reads source state from the actual same-campaign NPC on
// preview/reconnect and again under the action transaction before foe spells.
// No source ID or condition is serialized in the encounter.
func SyncBefuddlement(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, e *combat.Encounter, lock bool) error {
	if e == nil || e.Status != "active" {
		return nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	for i := range e.Actors {
		a := &e.Actors[i]
		a.BefuddlementCast = ""
		if !e.IsFoe(a.ID) || !BefuddlementRoster(e.RosterOf(a.ID)) {
			continue
		}
		var raw []byte
		if err := db.QueryRow(ctx, `SELECT properties->'`+BefuddlementKey+`' FROM npcs WHERE campaign_id=$1 AND id=$2`+locking, campaign, a.ID).Scan(&raw); err != nil {
			return err
		}
		held, err := decodeBefuddlement(raw, a.ID)
		if err != nil {
			return err
		}
		if held != nil {
			if err := verifiedBefuddlementSource(ctx, db, campaign, held); err != nil {
				return err
			}
			a.BefuddlementCast = held.CastID.String()
		}
	}
	return nil
}

// BefuddlementRevision privately binds a prepared action to exact current
// source state without disclosing a hidden actor or its ledger in the preview.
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

// Require the same-campaign committed prepared spell and failed-save receipt,
// not an arbitrary UUID in NPC properties or a successful cast replay.
func verifiedBefuddlementSource(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, e *BefuddlementEffect) error {
	var input string
	var receipt []byte
	if err := db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, e.CastID).Scan(&input, &receipt); err != nil {
		return fmt.Errorf("The creature's saved Magic restriction needs adjudication.")
	}
	raw, ok := strings.CutPrefix(input, "Prepared action: ")
	var request struct {
		ActionID  uuid.UUID    `json:"action_id"`
		Intent    ActionIntent `json:"intent"`
		TargetID  uuid.UUID    `json:"target_id"`
		TargetIDs []uuid.UUID  `json:"target_ids"`
	}
	var r srd521.CohortCastReceipt
	if !ok || json.Unmarshal([]byte(raw), &request) != nil || json.Unmarshal(receipt, &r) != nil || request.ActionID != e.CastID || request.Intent.ActorID != e.CasterID || request.Intent.Kind != srd521.SpellCast || request.TargetID != e.TargetID || len(request.TargetIDs) != 0 || r.Spell != srd521.BefuddlementSpell || r.BefuddlementSave == nil || r.BefuddlementSave.Success || len(r.Results) != 1 || r.Results[0].TargetID != e.TargetID.String() {
		return fmt.Errorf("The creature's saved Magic restriction needs adjudication.")
	}
	return nil
}
