package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The GM rulings of the crafting project ledger. A ruling is typed, names the GM
// who made it and stays out of the public history until it is disclosed. The
// engine stores what the GM says and infers nothing.

const gmCraftingTool = "gm_crafting"

// CraftRulingDeclaration is one ruling for one character's product. Disclosed
// puts its value in the public history at once.
type CraftRulingDeclaration struct {
	ActorID   uuid.UUID       `json:"actor_id"`
	Product   string          `json:"product"`
	Kind      string          `json:"kind"`
	Value     json.RawMessage `json:"value"`
	Disclosed bool            `json:"disclosed,omitempty"`
	Roll      bool            `json:"roll,omitempty"`
	ActionID  uuid.UUID       `json:"action_id,omitempty"`
}

// disclosureText is the history line of a disclosed ruling.
func disclosureText(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, r game.CraftRuling) (string, error) {
	value, err := srd521.ParseCraftRuling(r.Kind, r.Value)
	if err != nil {
		return "", err
	}
	var name string
	if err := tx.QueryRow(ctx, `SELECT name FROM player_characters WHERE id=$1 AND campaign_id=$2`, r.CharacterID, campaignID).Scan(&name); err != nil {
		return "", err
	}
	return fmt.Sprintf("GM ruling disclosed: for %s's %s, %s.", name, game.CraftProductName(r.Product), srd521.DescribeCraftRuling(r.Kind, value)), nil
}

func recordCraftDisclosure(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, r game.CraftRuling) error {
	text, err := disclosureText(ctx, tx, campaignID, r)
	if err != nil {
		return err
	}
	return recordRuling(ctx, tx, campaignID, gmCraftingTool, map[string]any{"change": "disclosed", "product": r.Product, "kind": r.Kind, "value": r.Value}, text)
}

// RecordCraftRuling saves one typed ruling by the campaign's GM, its owner. The
// next start that relies on it attaches it to its project.
func (e *Engine) RecordCraftRuling(ctx context.Context, campaignID, ownerID uuid.UUID, d CraftRulingDeclaration) (*game.CraftRuling, error) {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	defer done()
	procedure, ok := srd521.CraftProcedureFor(game.CraftProcedures(), d.Product)
	if !ok {
		return nil, RulingRefusal{Reason: srd521.CraftRefusalFor(d.Product)}
	}
	if !slices.Contains(procedure.RulingKinds, d.Kind) {
		return nil, RulingRefusal{Reason: fmt.Sprintf("The %s procedure takes no %q ruling.", procedure.ID, d.Kind)}
	}
	if d.Roll {
		return e.rollMagicMaterials(ctx, tx, campaignID, ownerID, d, procedure)
	}
	if d.ActionID != uuid.Nil {
		return nil, RulingRefusal{Reason: "action_id is only for a rolled check"}
	}
	if _, err := srd521.ParseCraftRuling(d.Kind, d.Value); err != nil {
		return nil, RulingRefusal{Reason: err.Error()}
	}
	if err := rulingCharacter(ctx, tx, campaignID, ownerID, d.ActorID); err != nil {
		return nil, err
	}
	var open bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM srd521_crafting_rulings WHERE campaign_id=$1 AND character_id=$2 AND product=$3 AND kind=$4 AND status='open')`, campaignID, d.ActorID, d.Product, d.Kind).Scan(&open); err != nil {
		return nil, err
	}
	if open {
		return nil, conflict("That ruling is already open; withdraw it first.")
	}
	ruling := &game.CraftRuling{CharacterID: d.ActorID, Procedure: procedure.ID, Product: d.Product, Kind: d.Kind, Disclosed: d.Disclosed, Status: "open"}
	if err := tx.QueryRow(ctx, `INSERT INTO srd521_crafting_rulings(campaign_id,character_id,procedure,product,kind,value,gm_user_id,disclosed) SELECT id,$2,$3,$4,$5,$6,created_by,$7 FROM campaigns WHERE id=$1 AND created_by IS NOT NULL RETURNING id,value,gm_user_id`,
		campaignID, d.ActorID, procedure.ID, d.Product, d.Kind, []byte(d.Value), d.Disclosed).Scan(&ruling.ID, &ruling.Value, &ruling.GMUserID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, conflict("The campaign has no recorded GM.")
		}
		return nil, err
	}
	if d.Disclosed {
		return ruling, recordCraftDisclosure(ctx, tx, campaignID, *ruling)
	}
	// An undisclosed ruling leaves no kind, product or value in the history.
	return ruling, recordRuling(ctx, tx, campaignID, gmCraftingTool, map[string]string{"change": "recorded"}, "GM ruling: recorded a crafting ruling.")
}

// rulingByID locks the campaign's rulings and returns one that is not
// withdrawn.
func rulingByID(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID) (*game.CraftRuling, error) {
	rulings, err := game.ReadCraftRulings(ctx, tx, campaignID, true)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(rulings, func(r game.CraftRuling) bool { return r.ID == id })
	if i < 0 {
		return nil, ErrRulingNotFound
	}
	return &rulings[i], nil
}

// DiscloseCraftRuling puts a saved ruling's value in the public history. The
// ruling itself does not change.
func (e *Engine) DiscloseCraftRuling(ctx context.Context, campaignID, ownerID, rulingID uuid.UUID) (*game.CraftRuling, error) {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	defer done()
	ruling, err := rulingByID(ctx, tx, campaignID, rulingID)
	if err != nil {
		return nil, err
	}
	if ruling.Disclosed {
		return nil, conflict("That ruling is already disclosed.")
	}
	if _, err := tx.Exec(ctx, `UPDATE srd521_crafting_rulings SET disclosed=true,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, rulingID, campaignID); err != nil {
		return nil, err
	}
	ruling.Disclosed = true
	return ruling, recordCraftDisclosure(ctx, tx, campaignID, *ruling)
}

// WithdrawCraftRuling withdraws a ruling no project has relied on.
func (e *Engine) WithdrawCraftRuling(ctx context.Context, campaignID, ownerID, rulingID uuid.UUID) error {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return err
	}
	defer done()
	ruling, err := rulingByID(ctx, tx, campaignID, rulingID)
	if err != nil {
		return err
	}
	if ruling.Status != "open" {
		return conflict("A ruling a project relied on is not withdrawn.")
	}
	if _, err := tx.Exec(ctx, `UPDATE srd521_crafting_rulings SET status='withdrawn',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, rulingID, campaignID); err != nil {
		return err
	}
	return recordRuling(ctx, tx, campaignID, gmCraftingTool, map[string]string{"change": "withdrawn"}, "GM ruling: withdrew a crafting ruling.")
}

// CraftRulings reads the campaign's rulings for the GM.
func (e *Engine) CraftRulings(ctx context.Context, campaignID, ownerID uuid.UUID) ([]game.CraftRuling, error) {
	tx, done, err := e.beginRuling(ctx, campaignID, ownerID)
	if err != nil {
		return nil, err
	}
	defer done()
	rulings, err := game.ReadCraftRulings(ctx, tx, campaignID, false)
	if err != nil {
		return nil, err
	}
	for i := range rulings {
		check := &game.MagicMaterialCheck{}
		err = tx.QueryRow(ctx, `SELECT action_id,location_id,settlement,day,percentile,available FROM srd521_magic_material_checks WHERE campaign_id=$1 AND ruling_id=$2`, campaignID, rulings[i].ID).Scan(&check.ActionID, &check.LocationID, &check.Settlement, &check.Day, &check.Percentile, &check.Available)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		rulings[i].MaterialCheck = check
	}
	return rulings, nil
}

// PreviewCraftAction prepares a project start or one workday of the acting
// character for the TUI. Preparation never writes.
func (e *Engine) PreviewCraftAction(ctx context.Context, campaignID uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	if e.baseDB == nil || intent.Kind != srd521.CraftStart && !srd521.IsCrafting(intent.Kind) {
		return nil, ErrActionRefresh
	}
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	intent.ActorID = pc.ID
	prepared, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}

// CraftState reads the acting character's crafting state for the TUI. It is nil
// when nothing about crafting applies.
func (e *Engine) CraftState(ctx context.Context, campaignID uuid.UUID) (*srd521.SheetCrafting, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	_, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	return game.ReadSheetCrafting(ctx, e.baseDB, campaignID, pc)
}
