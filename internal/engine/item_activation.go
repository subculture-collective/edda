package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmItemActivation commits one prepared item action in the confirmation
// transaction: the item row's attunement, charges or quantity, the effect, and
// for attunement the Short Rest's hour and the dawns it passes.
func confirmItemActivation(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, request PreparedAction, dice srd521.Dice) (*srd521.ItemReceipt, error) {
	plan := prepared.Item
	if plan != nil && plan.TinderboxFire != nil {
		return confirmTinderboxFire(ctx, tx, campaignID, pc, prepared, request)
	}
	if plan != nil && plan.OilSquare != nil {
		return confirmOilSquare(ctx, tx, campaignID, pc, prepared, request)
	}
	if plan != nil && plan.Goodberry != nil {
		return confirmGoodberry(ctx, tx, campaignID, pc, prepared, request)
	}
	if plan != nil && plan.PurchasedSignal {
		return confirmPurchasedSignal(pc, prepared)
	}
	if plan == nil {
		return nil, ErrActionRefresh
	}
	item := plan.Record
	now := prepared.Clock
	r := &srd521.ItemReceipt{RulesVersion: "srd-5.2.1", Kind: request.Intent.Kind, ItemID: plan.ItemID.String(), Item: item.Name, TimeBefore: now, TimeAfter: now, AttunedBefore: len(plan.Attuned), AttunedAfter: len(plan.Attuned), FastHands: plan.FastHands, SourceIDs: []string{}}
	if item.Attuned {
		r.AttunedBefore++
		r.AttunedAfter++
	}
	if plan.HeldSummons != nil {
		return confirmHeldSummons(ctx, tx, campaignID, pc.ID, plan.HeldSummons, r)
	}
	if plan.Lamp != nil {
		return confirmLamp(ctx, tx, campaignID, pc.ID, plan.Lamp, r)
	}
	if plan.Book != nil {
		return consultBook(ctx, tx, campaignID, pc.ID, plan.Book, sheet, dice, r)
	}
	if plan.Writing != nil {
		return writePages(ctx, tx, campaignID, pc.ID, plan, r)
	}
	if u := plan.Tool; u != nil {
		check := u.Check
		enhanced, err := game.EnhanceAbilityCastID(ctx, tx, campaignID, pc.ID, check.Ability, now)
		if err != nil {
			return nil, err
		}
		check.Enhanced, check.Tester = enhanced, pc.ID.String()
		resolution, err := srd521.ResolveCheck(sheet, check, srd521.Difficulty{Value: u.DC, PlayerKnown: true, OutcomeKnown: true}, dice)
		if err != nil {
			return nil, err
		}
		receipt := resolution.PlayerReceipt()
		r.Utilize, r.Task, r.Action, r.Item = &receipt, u.Task, "utilize", u.Name
		r.SourceIDs = append([]string{u.Identity}, receipt.SourceIDs...)
		r.Reason = fmt.Sprintf("%s: %s. %s check %d vs DC %d, %s.", u.Name, strings.ReplaceAll(u.Task, "-", " "), check.Ability, receipt.Total, u.DC, receipt.Outcome)
		return r, nil
	}
	if plan.Pack != nil {
		return unpackEquipment(ctx, tx, campaignID, pc.ID, plan, request, r)
	}
	if plan.Potion != nil {
		if r.Action = "minutes"; plan.Bonus {
			r.Action = "bonus"
		}
		return r, confirmPotion(ctx, tx, campaignID, pc, sheet, prepared, request, r, dice)
	}
	if plan.Study != nil {
		return r, confirmStudy(ctx, tx, campaignID, pc, plan, r)
	}
	actionID := request.ActionID.String()
	switch request.Intent.Kind {
	case srd521.ItemAttune, srd521.ItemUnattune:
		r.Action, r.TimeAfter = "short-rest", now+3600
		r.SourceIDs = []string{"srd-5.2.1:content/magic-items/attunement", "srd-5.2.1:content/rules-glossary/short-rest"}
		if request.Intent.Kind == srd521.ItemAttune {
			if _, err := srd521.Attune(sheet, plan.Attuned, srd521.AttuneRequest{ItemFacts: item.ItemFacts, FocusedShortRest: true}); err != nil {
				return nil, ErrActionRefresh
			}
			if err := setItemProperties(ctx, tx, campaignID, pc.ID, plan.ItemID, map[string]any{srd521.ItemAttunedKey: true}); err != nil {
				return nil, err
			}
			r.AttunedAfter++
			r.Reason = fmt.Sprintf("%s spends a Short Rest focusing on the %s and is now attuned to it (%d of %d items).", pc.Name, r.Item, r.AttunedAfter, srd521.AttunementLimit(sheet))
		} else {
			if srd521.UnattuneReason(item) != "" {
				return nil, ErrActionRefresh
			}
			if _, err := tx.Exec(ctx, `UPDATE items SET properties=properties-$1::text,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND player_character_id=$4`, srd521.ItemAttunedKey, plan.ItemID, campaignID, pc.ID); err != nil {
				return nil, err
			}
			r.AttunedAfter--
			r.Reason = fmt.Sprintf("%s spends a Short Rest focusing on the %s and ends the attunement (%d items attuned).", pc.Name, r.Item, r.AttunedAfter)
		}
		if err := saveSpellClock(ctx, tx, campaignID, r.TimeAfter); err != nil {
			return nil, err
		}
		return r, nil
	}
	r.Action = srd521.ItemActivation(item.ID)
	if plan.Bonus {
		r.Action = "bonus"
	}
	if _, ok := srd521.WornPowerOf(item.ID); ok {
		return r, useWornPower(ctx, tx, campaignID, pc, sheet, prepared, r, actionID, dice)
	}
	switch {
	case item.ID == srd521.SignalWhistleID:
		distance := srd521.SignalWhistleFeet
		whistle, err := srd521.UseSignalWhistle(item.ItemFacts, srd521.ActionUtilize, &distance)
		if err != nil {
			return nil, ErrActionRefresh
		}
		r.Whistle, r.SourceIDs = whistle, whistle.SourceIDs
		r.Reason = fmt.Sprintf("%s blows the Signal Whistle; it can be heard out to %d feet.", pc.Name, srd521.SignalWhistleFeet)
	case item.ID == srd521.WandOfMagicDetectionID:
		cast, err := srd521.UseWand(sheet, item.ItemFacts, srd521.ActionMagic, dice)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if err := setItemProperties(ctx, tx, campaignID, pc.ID, plan.ItemID, map[string]any{srd521.ItemChargesKey: cast.ChargesAfter}); err != nil {
			return nil, err
		}
		sensed := len(srd521.SensedDetectMagic(prepared.Magic)) > 0
		r.Wand, r.MagicSensed, r.SourceIDs = cast, &sensed, cast.SourceIDs
		r.Reason = fmt.Sprintf("%s casts Detect Magic from the wand: charges %d to %d. %s", pc.Name, cast.ChargesBefore, cast.ChargesAfter, sensedText(sensed))
		if cast.Charge.Conserved {
			r.Reason += " Use Magic Device rolled a 6: no charge expended."
		}
	case item.ID == srd521.RingOfJumpingID:
		jump, err := srd521.CastRingOfJumping(item.ItemFacts, true, pc.ID.String(), pc.ID.String(), actionID, now)
		if err != nil {
			return nil, ErrActionRefresh
		}
		if err := storeRangerEffect(ctx, tx, campaignID, pc.ID, jump, now); err != nil {
			return nil, err
		}
		r.Jump = &jump
		r.SourceIDs = []string{"srd-5.2.1:content/items/ring-of-jumping", "srd-5.2.1:content/spells/jump"}
		r.Reason = fmt.Sprintf("%s casts Jump from the Ring of Jumping: for 1 minute, once on each turn, a jump of up to 30 feet for 10 feet of movement.", pc.Name)
	case item.ID == srd521.FlameTongueID:
		if srd521.FlamesReason(item.ItemFacts) != "" {
			return nil, ErrActionRefresh
		}
		magic, _ := srd521.ReadMagicItem(plan.Properties)
		lit := !magic.Lit
		if err := setItemProperties(ctx, tx, campaignID, pc.ID, plan.ItemID, map[string]any{srd521.ItemLitKey: lit}); err != nil {
			return nil, err
		}
		r.Lit, r.SourceIDs = &lit, []string{"srd-5.2.1:content/items/" + srd521.FlameTongueID}
		r.Reason = fmt.Sprintf("%s says the command word, and the %s goes out.", pc.Name, item.Name)
		if lit {
			r.Reason = fmt.Sprintf("%s says the command word, and flames engulf the %s: 2d6 extra Fire damage on each hit.", pc.Name, item.Name)
		}
	case item.ID == srd521.PeriaptOfHealthID || item.ID == srd521.PearlOfPowerID:
		if err := useWornItem(ctx, tx, campaignID, pc, sheet, prepared, r, dice); err != nil {
			return nil, err
		}
	default:
		return nil, ErrActionRefresh
	}
	if plan.FastHands {
		r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/rogue/thief/fast-hands")
		r.Reason += " Fast Hands: the Bonus Action."
	}
	return r, nil
}

func sensedText(sensed bool) string {
	if sensed {
		return "You sense magic within 30 feet."
	}
	return "You sense no magic within 30 feet."
}

// consumeItem uses up one of an owned stack whose size the preparation read.
func consumeItem(ctx context.Context, tx pgx.Tx, campaignID, actorID, itemID uuid.UUID, quantity int) error {
	return consumeSome(ctx, tx, campaignID, actorID, itemID, quantity, 1)
}

// consumeSome uses up n of an item that the preview counted.
func consumeSome(ctx context.Context, tx pgx.Tx, campaignID, actorID, itemID uuid.UUID, quantity, n int) error {
	return guarded(ctx, tx, `UPDATE items SET quantity=quantity-$5,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND quantity>=$5`, itemID, campaignID, actorID, quantity, n)
}

// destroyItem removes a single item of the actor's: nothing of it is left to
// hold or to be attuned to.
func destroyItem(ctx context.Context, tx pgx.Tx, campaignID, actorID, itemID uuid.UUID) error {
	tag, err := tx.Exec(ctx, `DELETE FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1`, itemID, campaignID, actorID)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrActionRefresh
	}
	return err
}

// setItemProperties merges keys into one of the actor's item rows.
func setItemProperties(ctx context.Context, tx pgx.Tx, campaignID, actorID, itemID uuid.UUID, keys map[string]any) error {
	encoded, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET properties=properties||$1::jsonb,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND player_character_id=$4`, encoded, itemID, campaignID, actorID)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrActionRefresh
	}
	return err
}
