package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmOilDouse(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, a *game.StoredAction, enc *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.OilDouseReceipt, error) {
	plan := a.OilDouse
	target := plan.Target(request.TargetID)
	if target == nil || !activeEncounter(enc) {
		return nil, ErrActionRefresh
	}
	if err := enc.PlayerAttackRoll(false, false); err != nil {
		return nil, err
	}
	var save srd521.SaveRoll
	targetName := ""
	if target.Object != nil {
		if target.Object.GlassBottle == nil {
			return nil, ErrActionRefresh
		}
		targetName = target.Object.Name
		// Breaking Objects, SRD 5.2.1 p178: a non-ability-score object fails all
		// saves. This source profile has no ability scores; no die is consumed.
		save = srd521.SaveRoll{DC: plan.DC, Auto: true, Success: false}
	} else {
		if target.Facts == nil {
			return nil, ErrActionRefresh
		}
		targetName = target.Facts.Name
		// Existing exact Dex/cover/condition owner handles the creature's genuine
		// save; mundane Oil does not trigger Magic Resistance.
		saver, err := saverForFacts(ctx, tx, campaign, pc.ID, target.ID, "dexterity", target.Cover, plan.DC, enc, target.Facts)
		if err != nil {
			return nil, err
		}
		actor := encounterActor(enc, target.ID)
		if actor == nil {
			return nil, ErrActionRefresh
		}
		saver.Save.Advantage = enc.DodgingOnDexSave(target.ID) || enc.Hasted(target.ID)
		saver.Save.Disadvantage = saver.Save.Disadvantage || actor.Conditions.SaveDisadvantage("dexterity") != ""
		if term, ok := srd521.ExhaustionTerm(actor.Exhaustion); ok {
			saver.Save.Modifier += term.Value
		}
		save, err = saver.Save.Roll(dice)
		if err != nil {
			return nil, err
		}
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND properties=$5::jsonb`, plan.ItemID, campaign, pc.ID, plan.Quantity, plan.Properties)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	r := &srd521.OilDouseReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.OilDouse, Target: targetName, Save: save, Coated: !save.Success, QuantityBefore: plan.Quantity, QuantityAfter: plan.Quantity - 1, SourceIDs: []string{srd521.OilDouseIdentity, "srd-5.2.1:content/actions/attack"}}
	r.Reason = fmt.Sprintf("One Oil flask and one attack spent: %s succeeds on the DC %d Dexterity save.", r.Target, plan.DC)
	if r.Coated {
		coat := srd521.OilCoating{ActionID: request.ActionID, CasterID: pc.ID, StartedAt: a.Clock, ExpiresAt: a.Clock + srd521.OilDrySeconds}
		raw, err := json.Marshal(coat)
		if err != nil {
			return nil, err
		}
		if target.Object != nil {
			tag, err = tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{srd521_oil_coating}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND properties#>>'{srd521_agreed_glass_bottle,profile}'=$4 AND (properties#>>'{srd521_agreed_glass_bottle,hp}')::int=$5`, target.ID, campaign, raw, game.GlassBottleProfile, target.Object.GlassBottle.HP)
		} else {
			tag, err = tx.Exec(ctx, `UPDATE npcs SET properties=jsonb_set(properties,'{srd521_oil_coating}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive AND hp>0`, target.ID, campaign, raw)
		}

		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		r.ExpiresAt = coat.ExpiresAt
		r.Reason = fmt.Sprintf("One Oil flask and one attack spent: %s fails the DC %d Dexterity save and is coated for 1 minute.", r.Target, plan.DC)
		if target.Object != nil {
			r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/rules-glossary/breaking-objects")
			r.Reason = fmt.Sprintf("One Oil flask and one attack spent: %s automatically fails the DC %d Dexterity save because the object has no ability scores; coated for 1 minute.", r.Target, plan.DC)
		}
	}
	return r, nil
}
func (e *Engine) PreviewOilDouse(ctx context.Context, campaign, item uuid.UUID) (*game.ActionPreview, error) {
	a, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.OilDouse, EntryID: item.String()})
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, ErrActionRefresh
	}
	return a.Preview, nil
}
