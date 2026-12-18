package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// rollMagicMaterials is called with the authenticated campaign and turn locks.
// It uses the established scene settlement owner and the crafter’s location;
// neither settlement, calendar day, nor percentile is accepted from a client.
func (e *Engine) rollMagicMaterials(ctx context.Context, tx pgx.Tx, campaign, owner uuid.UUID, d CraftRulingDeclaration, procedure srd521.CraftProcedure) (*game.CraftRuling, error) {
	if procedure.ID != srd521.ProcedureMagicCrafting || d.Kind != srd521.RulingMaterialAvailability || d.ActionID == uuid.Nil || len(d.Value) != 0 {
		return nil, RulingRefusal{Reason: "A material check requires a qualified magic product, action_id and no client value."}
	}
	// Recover the original result, even after its ruling has been consumed or
	// replaced. Compare the original submitted fields, not today’s location.
	r := &game.CraftRuling{}
	check := &game.MagicMaterialCheck{ActionID: d.ActionID}
	var disclosed bool
	err := tx.QueryRow(ctx, `SELECT r.id,r.character_id,r.procedure,r.product,r.project_id,r.kind,r.value,r.gm_user_id,r.disclosed,r.status,m.location_id,m.settlement,m.day,m.percentile,m.available,m.disclosed
 FROM srd521_magic_material_checks m JOIN srd521_crafting_rulings r ON r.id=m.ruling_id WHERE m.campaign_id=$1 AND m.action_id=$2`, campaign, d.ActionID).Scan(&r.ID, &r.CharacterID, &r.Procedure, &r.Product, &r.ProjectID, &r.Kind, &r.Value, &r.GMUserID, &r.Disclosed, &r.Status, &check.LocationID, &check.Settlement, &check.Day, &check.Percentile, &check.Available, &disclosed)
	if err == nil {
		if r.CharacterID != d.ActorID || r.Product != d.Product || r.Kind != d.Kind || disclosed != d.Disclosed {
			return nil, conflict("That action_id was already used with different material-check terms.")
		}
		r.MaterialCheck = check
		return r, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if err := rulingCharacter(ctx, tx, campaign, owner, d.ActorID); err != nil {
		return nil, err
	}
	var location *uuid.UUID
	var settlement string
	err = tx.QueryRow(ctx, `SELECT p.current_location_id,COALESCE((SELECT tool_calls->0->'Arguments'->>'class' FROM session_logs WHERE campaign_id=p.campaign_id AND input_type='meta' AND tool_calls->0->>'Tool'=$3 AND tool_calls->0->'Arguments'->>'location_id'=p.current_location_id::text ORDER BY turn_number DESC LIMIT 1),'') FROM player_characters p WHERE p.campaign_id=$1 AND p.id=$2`, campaign, d.ActorID, game.SettlementTool).Scan(&location, &settlement)
	if err != nil {
		return nil, err
	}
	if location == nil {
		return nil, RulingRefusal{Reason: "The GM must record a settlement at the crafter’s location."}
	}
	if _, err := srd521.MagicMaterialAvailability(settlement, 1); err != nil {
		return nil, RulingRefusal{Reason: err.Error()}
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return nil, err
	}
	day := now/86400 + 1
	var failDay int
	// A failed check survives withdrawal. A later explicit GM ruling supersedes
	// the wait, but a failed rolled ruling cannot be withdrawn to reroll early.
	err = tx.QueryRow(ctx, `SELECT COALESCE(MAX(m.day),0) FROM srd521_magic_material_checks m JOIN srd521_crafting_rulings r ON r.id=m.ruling_id
 WHERE m.campaign_id=$1 AND m.character_id=$2 AND m.product=$3 AND NOT m.available
 AND NOT EXISTS (SELECT 1 FROM srd521_crafting_rulings direct WHERE direct.campaign_id=m.campaign_id AND direct.character_id=m.character_id AND direct.product=m.product AND direct.kind=$4 AND direct.created_at>r.created_at AND NOT EXISTS (SELECT 1 FROM srd521_magic_material_checks later WHERE later.ruling_id=direct.id))`, campaign, d.ActorID, d.Product, d.Kind).Scan(&failDay)
	if err != nil {
		return nil, err
	}
	if failDay > 0 && day-failDay < 7 {
		return nil, conflict("Wait at least 7 campaign days after a failed material check.")
	}
	// Only a previous failed rolled ruling can be automatically superseded.
	var prior uuid.UUID
	var failed bool
	err = tx.QueryRow(ctx, `SELECT r.id,COALESCE(NOT m.available,false) FROM srd521_crafting_rulings r LEFT JOIN srd521_magic_material_checks m ON m.ruling_id=r.id WHERE r.campaign_id=$1 AND r.character_id=$2 AND r.product=$3 AND r.kind=$4 AND r.status='open'`, campaign, d.ActorID, d.Product, d.Kind).Scan(&prior, &failed)
	if err == nil {
		if !failed {
			return nil, conflict("A material ruling is already open; a saved result cannot be rerolled.")
		}
		if _, err = tx.Exec(ctx, `UPDATE srd521_crafting_rulings SET status='withdrawn',updated_at=clock_timestamp() WHERE id=$1`, prior); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	// A withdrawn success is not an opportunity to reroll an already saved
	// result. A deliberate direct GM ruling or a consumed success is different.
	var withdrawnSuccess bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_crafting_rulings r JOIN srd521_magic_material_checks m ON m.ruling_id=r.id WHERE r.campaign_id=$1 AND r.character_id=$2 AND r.product=$3 AND r.kind=$4 AND r.status='withdrawn' AND m.available AND NOT EXISTS (SELECT 1 FROM srd521_crafting_rulings later WHERE later.campaign_id=r.campaign_id AND later.character_id=r.character_id AND later.product=r.product AND later.kind=r.kind AND later.created_at>r.created_at))`, campaign, d.ActorID, d.Product, d.Kind).Scan(&withdrawnSuccess)
	if err != nil {
		return nil, err
	}
	if withdrawnSuccess {
		return nil, conflict("A saved successful material check cannot be rerolled; record a direct GM ruling instead.")
	}
	dice := e.actionDice
	if dice == nil {
		dice = actionDice{}
	}
	percentile := dice.Intn(100) + 1
	available, err := srd521.MagicMaterialAvailability(settlement, percentile)
	if err != nil {
		return nil, err
	}
	value, _ := json.Marshal(available)
	r = &game.CraftRuling{CharacterID: d.ActorID, Procedure: procedure.ID, Product: d.Product, Kind: d.Kind, Disclosed: d.Disclosed, Status: "open"}
	err = tx.QueryRow(ctx, `INSERT INTO srd521_crafting_rulings(campaign_id,character_id,procedure,product,kind,value,gm_user_id,disclosed) SELECT id,$2,$3,$4,$5,$6,created_by,$7 FROM campaigns WHERE id=$1 AND created_by IS NOT NULL RETURNING id,value,gm_user_id`, campaign, d.ActorID, procedure.ID, d.Product, d.Kind, value, d.Disclosed).Scan(&r.ID, &r.Value, &r.GMUserID)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO srd521_magic_material_checks(campaign_id,action_id,ruling_id,character_id,product,location_id,settlement,day,percentile,available,disclosed) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, campaign, d.ActionID, r.ID, d.ActorID, d.Product, *location, settlement, day, percentile, available, d.Disclosed)
	if err != nil {
		return nil, err
	}
	r.MaterialCheck = &game.MagicMaterialCheck{ActionID: d.ActionID, LocationID: *location, Settlement: settlement, Day: day, Percentile: percentile, Available: available}
	if d.Disclosed {
		return r, recordCraftDisclosure(ctx, tx, campaign, *r)
	}
	return r, recordRuling(ctx, tx, campaign, gmCraftingTool, map[string]string{"change": "recorded"}, "GM ruling: recorded a crafting ruling.")
}
