package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmCraftStart opens the project a paid start prepared, saves its fixed
// descriptor and attaches the rulings it relied on, in the transaction of the
// payment.
func confirmCraftStart(ctx context.Context, tx pgx.Tx, campaignID, characterID uuid.UUID, plan *game.CraftStartPlan) (uuid.UUID, error) {
	if plan.IncorporatedPlate != uuid.Nil {
		if plan.Descriptor.Product.Identity != srd521.PlusOnePlateIdentity || plan.Descriptor.CostCP != srd521.MagicPlateMaterialsCP {
			return uuid.Nil, ErrActionRefresh
		}
		tag, err := tx.Exec(ctx, `DELETE FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 AND NOT equipped AND properties->>'srd521_item'=$4`, plan.IncorporatedPlate, campaignID, characterID, srd521.PlateArmorIdentity)
		if err != nil {
			return uuid.Nil, err
		}
		if tag.RowsAffected() != 1 {
			return uuid.Nil, ErrActionRefresh
		}
	}
	descriptor, err := json.Marshal(plan.Descriptor)
	if err != nil {
		return uuid.Nil, err
	}
	var projectID uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO srd521_crafting_projects(campaign_id,character_id,procedure,product,descriptor,required_days,started_day) VALUES($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		campaignID, characterID, plan.Descriptor.Procedure, plan.Descriptor.Product.Identity, descriptor, plan.Descriptor.Days, plan.StartedDay).Scan(&projectID); err != nil {
		return uuid.Nil, fmt.Errorf("open crafting project: %w", err)
	}
	for _, ruling := range plan.Rulings {
		if err := attachCraftRuling(ctx, tx, campaignID, projectID, ruling); err != nil {
			return uuid.Nil, err
		}
	}
	return projectID, nil
}

// attachCraftRuling binds one open ruling to the project that relies on it.
func attachCraftRuling(ctx context.Context, tx pgx.Tx, campaignID, projectID uuid.UUID, ruling game.CraftRuling) error {
	tag, err := tx.Exec(ctx, `UPDATE srd521_crafting_rulings SET status='used',project_id=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND status='open' AND disclosed=$4`, projectID, ruling.ID, campaignID, ruling.Disclosed)
	if err == nil && tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return err
}

// confirmCraftWorkday records one workday for every participant and, on the
// last one, creates the project's one item. The caller then writes the public
// history. The campaign clock is not advanced.
func confirmCraftWorkday(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, prepared *game.StoredAction, request PreparedAction) (*srd521.CraftReceipt, error) {
	plan := prepared.Work
	if plan == nil {
		return nil, ErrActionRefresh
	}
	project := plan.Project
	for _, participant := range plan.Participants {
		if _, err := tx.Exec(ctx, `INSERT INTO srd521_crafting_workdays(project_id,campaign_id,character_id,day,hours,action_id) VALUES($1,$2,$3,$4,$5,$6)`, project.ID, campaignID, participant, plan.Day, plan.Hours, request.ActionID); err != nil {
			return nil, fmt.Errorf("record workday: %w", err)
		}
	}
	if plan.Ruling != nil {
		if err := attachCraftRuling(ctx, tx, campaignID, project.ID, *plan.Ruling); err != nil {
			return nil, err
		}
	}
	if plan.Material != nil {
		if err := consumeMaterial(ctx, tx, campaignID, project.CharacterID, plan.Material); err != nil {
			return nil, err
		}
	}
	var itemID, completion *uuid.UUID
	status := "open"
	if plan.Completes {
		id, err := createCraftedItem(ctx, tx, campaignID, project, request.ActionID, plan.Scribe)
		if err != nil {
			return nil, err
		}
		itemID, completion, status = &id, &request.ActionID, "completed"
	}
	tag, err := tx.Exec(ctx, `UPDATE srd521_crafting_projects SET status=$1,item_id=$2,completion_action=$3,revision=revision+1,updated_at=clock_timestamp() WHERE id=$4 AND campaign_id=$5 AND status='open' AND revision=$6`, status, itemID, completion, project.ID, campaignID, project.Revision)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	receipt := plan.Receipt
	return &receipt, nil
}

// createCraftedItem creates the product once, unequipped and unused. Its
// acquisition record names the completion, so the sale rule can tell it apart.
// Only a procedure whose product has an existing resolver sets srd521_id.
func createCraftedItem(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, project game.CraftProject, actionID uuid.UUID, scribe *srd521.ScribeValues) (uuid.UUID, error) {
	product := project.Descriptor.Product
	members := map[string]any{
		"srd521_item":        product.Identity,
		"srd521_acquisition": map[string]any{"kind": "crafting", "crafting_receipt": actionID, "project": project.ID},
	}
	if project.Descriptor.Procedure == srd521.ProcedureEldritchScribing {
		if scribe == nil || product.Identity != srd521.EldritchScrollIdentity || product.Slug != "" {
			return uuid.Nil, ErrActionRefresh
		}
		members["srd521_scribed_cantrip"] = scribe
	}
	if project.Descriptor.Procedure == srd521.ProcedureScrollScribing {
		spell, ok := srd521.ScribableSpellFor(product.Identity)
		if !ok || scribe == nil || scribe.Spell != spell.Spell {
			return uuid.Nil, ErrActionRefresh
		}
		// The row is an ordinary Spell Scroll of the spell's level. The scribe's
		// values are written here once and nothing updates them.
		members["srd521_item"] = srd521.ScrollVariant(spell.Level)
		members[srd521.ItemScrollKey] = srd521.ScrollFacts{Spell: spell.Spell, Level: spell.Level}
		members[srd521.ItemScribeKey] = scribe
	}
	if product.Slug != "" {
		members["srd521_id"] = product.Slug
	}
	if product.Base != "" {
		members["srd521_base"] = product.Base
	}
	rarity := product.Rarity
	if rarity == "" {
		rarity = "common"
	}
	properties, err := json.Marshal(members)
	if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	if err := tx.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,$4,$5,false,1,$6) RETURNING id`, campaignID, project.CharacterID, product.Name, product.ItemType, rarity, properties).Scan(&id); err != nil {
		return uuid.Nil, fmt.Errorf("create crafted item: %w", err)
	}
	return id, nil
}
