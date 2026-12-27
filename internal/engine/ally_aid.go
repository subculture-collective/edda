package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// resolveAllyAid runs one round outside encounters in which a prepared,
// locked ally helps the Unconscious player: the Help action to stabilize, or
// a Potion of Healing from the player's inventory. Healing from 0 HP ends
// Unconscious through ApplyConditionChange (Prone remains) and clears the
// counts. A player still dying afterwards rolls the Death Saving Throw that
// starts their next turn. The caller advances the clock and records history.
func resolveAllyAid(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, request PreparedAction, dice srd521.Dice) (*srd521.ZeroHPReceipt, error) {
	helper := prepared.HealingTarget(request.TargetID)
	if helper == nil || pc.HP != 0 {
		return nil, ErrActionRefresh
	}
	saves, err := srd521.DecodeDeathSaves(pc.Stats)
	if err != nil {
		return nil, ErrActionRefresh
	}
	var r *srd521.ZeroHPReceipt
	if kit := prepared.HealersKit; kit != nil {
		r, err = srd521.ResolveHealersKit(saves, pc.MaxHP, kit.Uses)
		if err != nil {
			return nil, err
		}
		tag, err := tx.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,'{`+game.HealersKitUsesKey+`}',to_jsonb($4::int)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1 AND properties=$5::jsonb AND updated_at=$6`, kit.ID, campaignID, pc.ID, r.HealersKit.UsesAfter, kit.Properties, kit.Updated)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		r.Reason = fmt.Sprintf("%s uses one use of the authorized Healer’s Kit. Stable at 0 HP, still Unconscious; no Medicine check or Death Saving Throw. %d uses remain.", helper.Name, r.HealersKit.UsesAfter)
		if err := saveDeathSaves(ctx, tx, campaignID, pc.ID, r.After); err != nil {
			return nil, err
		}
	} else if request.Intent.EntryID == srd521.AllyAidMedicine {
		if r, err = srd521.ResolveAllyStabilize(saves, pc.MaxHP, helper.Medicine, dice, training(helper.Trained)...); err != nil {
			return nil, err
		}
		r.Reason = helper.Name + " takes the Help action. " + r.Reason
		if err := saveDeathSaves(ctx, tx, campaignID, pc.ID, r.After); err != nil {
			return nil, err
		}
	} else {
		itemID, err := uuid.Parse(request.Intent.EntryID)
		potion, quantity, owner := prepared.Potion, prepared.Quantity, &pc.ID
		if own := helper.Carries; own != nil {
			// The helper carries it: no character owns it.
			itemID, potion, quantity, owner, err = own.ID, own.Potion, own.Quantity, nil, nil
		}
		if err != nil {
			return nil, ErrActionRefresh
		}
		if game.IsPurchasedPotionHelper(*helper) {
			// The locked prepare already revalidated the exact actor, item,
			// helper, scene and opaque revision. The digest is not authority.
			if err := guarded(ctx, tx, `DELETE FROM srd521_potion_helper_rulings
				WHERE campaign_id=$1 AND actor_id=$2 AND item_id=$3 AND npc_id=$4 AND location_id=$5`,
				campaignID, pc.ID, itemID, helper.ID, pc.CurrentLocationID); err != nil {
				return nil, err
			}
		}
		healDice, err := beaconDice(ctx, tx, campaignID, pc.ID, prepared.Clock, dice)
		if err != nil {
			return nil, err
		}
		healing, err := srd521.ResolveAdministeredPotion(potion, 0, pc.MaxHP, healDice)
		if err != nil {
			return nil, err
		}
		tag, err := tx.Exec(ctx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id IS NOT DISTINCT FROM $3 AND quantity=$4 AND quantity>0`, db.ToPgUUID(itemID), db.ToPgUUID(campaignID), owner, quantity)
		if err != nil {
			return nil, err
		}
		if tag.RowsAffected() != 1 {
			return nil, ErrActionRefresh
		}
		healing.ItemID, healing.TargetID, healing.Target = itemID.String(), pc.ID.String(), pc.Name
		healing.QuantityBefore, healing.QuantityAfter = quantity, quantity-1
		if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, healing.HPAfter, pc.ID, campaignID); err != nil {
			return nil, err
		}
		if err := saveDeathSaves(ctx, tx, campaignID, pc.ID, srd521.DeathSaves{}); err != nil {
			return nil, err
		}
		r = srd521.AllyHealing(saves, pc.MaxHP, healing.HPAfter, healing, healing.SourceIDs)
		r.Reason = fmt.Sprintf("%s administers a %s: %s regains %d HP (0 to %d). Unconscious ends and Prone remains. One potion consumed; %d remain.", helper.Name, healing.Item, pc.Name, healing.Healing, healing.HPAfter, healing.QuantityAfter)
		if r.Condition, err = ApplyConditionChange(ctx, tx, campaignID, pc.ID, nil, srd521.ConditionChange{Condition: srd521.ConditionUnconscious, Apply: false}, dice); err != nil {
			return nil, err
		}
	}
	if game.IsPurchasedPotionHelper(*helper) {
		// Unlike the legacy fixture, the purchased item and certificate are
		// private. The shared public history only needs the mechanical result.
		r.Reason = "An authorized ally administered one Potion of Healing."
		r.Healing.ItemID, r.Healing.TargetID, r.Healing.Target = "", "", ""
	} else if prepared.HealersKit != nil && game.IsPurchasedKitHelper(*helper) {
		// Keep the purchased item's private helper binding out of the
		// shared/native receipt. No change to legacy Kit, Medicine or Potion.
		r.Reason = fmt.Sprintf("An authorized ally used one use of your Healer’s Kit. Stable at 0 HP, still Unconscious; no Medicine check or Death Saving Throw. %d uses remain.", r.HealersKit.UsesAfter)
	} else {
		r.HelperID, r.Helper = helper.ID.String(), helper.Name
	}
	r.TimeBefore, r.TimeAfter = prepared.Clock, prepared.Clock+6
	if r.HPAfter == 0 && !r.After.Stable {
		if r.DeathSave, err = rollDeathSave(ctx, tx, campaignID, pc.ID, nil, dice); err != nil {
			return nil, err
		}
		if r.DeathSave != nil {
			r.Reason += " Your next turn starts: " + r.DeathSave.Reason
		}
	}
	if err := saveSpellClock(ctx, tx, campaignID, r.TimeAfter); err != nil {
		return nil, err
	}
	return r, nil
}

func (e *Engine) PreviewHealersKitAid(ctx context.Context, campaign, kit uuid.UUID) (*game.ActionPreview, error) {
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.AllyAid, EntryID: kit.String() + game.HealersKitSuffix})
	if err != nil || p == nil {
		return nil, err
	}
	return p.Preview, nil
}

// PreviewAllyAid prepares existing Medicine or basic Potion aid for the trusted TUI.
// The acting character and allowed helpers are resolved by the shared action owner.
func (e *Engine) PreviewAllyAid(ctx context.Context, campaign uuid.UUID, entry string) (*game.ActionPreview, error) {
	if entry != srd521.AllyAidMedicine && entry != srd521.AllyAidOwnPotion {
		id, err := uuid.Parse(entry)
		if err != nil || id == uuid.Nil || entry != id.String() {
			return nil, ErrActionRefresh
		}
	}
	p, err := e.previewActorAction(ctx, campaign, game.ActionIntent{Kind: srd521.AllyAid, EntryID: entry})
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}
