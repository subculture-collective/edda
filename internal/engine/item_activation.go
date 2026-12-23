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
		return confirmTinderboxFire(ctx, tx, campaignID, pc, prepared, request, dice)
	}
	if plan != nil && plan.OilSquare != nil {
		return confirmOilSquare(ctx, tx, campaignID, pc, prepared, request)
	}
	if plan != nil && plan.Goodberry != nil {
		return confirmGoodberry(ctx, tx, campaignID, pc, prepared, request)
	}
	if plan != nil && plan.GreaterPotion != nil {
		return confirmGreaterPotion(ctx, tx, campaignID, pc, prepared, dice)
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
		check.Enhanced = enhanced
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
		recharges, err := rechargeAtDawn(ctx, tx, campaignID, r.TimeBefore, r.TimeAfter, dice)
		if err != nil {
			return nil, err
		}
		r.Recharges = recharges
		return r, nil
	}
	r.Action = srd521.ItemActivation(item.ID)
	if plan.Bonus {
		r.Action = "bonus"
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
	case item.ID == srd521.SpellScrollID && plan.Scroll != nil:
		if err := readScroll(ctx, tx, campaignID, pc, sheet, prepared, request, now, r, dice); err != nil {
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

// readScroll reads a Detect Magic or Aid scroll and consumes it when the
// reading used it up.
func readScroll(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, prepared *game.StoredAction, request PreparedAction, now int, r *srd521.ItemReceipt, dice srd521.Dice) error {
	plan := prepared.Item
	req := *plan.Scroll
	actionID := request.ActionID.String()
	var scroll *srd521.ScrollReceipt
	switch req.Spell {
	case srd521.DetectMagicID:
		out, err := srd521.ScrollDetectMagic(sheet, req, prepared.Magic, actionID, now, dice)
		if err != nil {
			return ErrActionRefresh
		}
		scroll = &out.Scroll
		if out.Scroll.Cast {
			r.MagicSensed = &out.Presence
		}
	case srd521.AidSpell:
		out, err := srd521.ScrollAid(sheet, req, []srd521.AidTarget{{ID: pc.ID.String(), Stored: plan.Aid, HP: pc.HP, MaxHP: pc.MaxHP}}, actionID, pc.ID.String(), now, dice)
		if err != nil {
			return ErrActionRefresh
		}
		scroll = &out.Scroll
		if len(out.Grants) == 1 {
			grant := out.Grants[0]
			effect, err := json.Marshal(grant.Effect)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE player_characters SET hp=$1,max_hp=$2,stats=jsonb_set(stats,'{`+srd521.AidKey+`}',$3::jsonb),updated_at=clock_timestamp() WHERE id=$4 AND campaign_id=$5`, grant.HPAfter, grant.MaxAfter, effect, pc.ID, campaignID); err != nil {
				return err
			}
			r.Aid = &grant
		}
	case srd521.LightSpell:
		out, err := srd521.UseScroll(sheet, req, dice)
		if err != nil {
			return ErrActionRefresh
		}
		scroll = out
		if out.Cast {
			object := prepared.LightObject(request.TargetID)
			if object == nil {
				return ErrActionRefresh
			}
			light, err := srd521.CastScrollLight(prepared.Light, object.ID.String(), object.Name, plan.LightColor, actionID, now)
			if err != nil {
				return ErrActionRefresh
			}
			if err := saveLight(ctx, tx, campaignID, pc.ID, light.After, !game.HasCasting(pc.Stats)); err != nil {
				return err
			}
			r.Light = light
		}
	default:
		return ErrActionRefresh
	}
	r.Scroll, r.SourceIDs = scroll, scroll.SourceIDs
	if scroll.Consumed {
		if err := consumeScroll(ctx, tx, campaignID, pc.ID, plan); err != nil {
			return err
		}
	}
	switch scroll.Outcome {
	case srd521.ScrollCast:
		r.Reason = fmt.Sprintf("%s reads the Spell Scroll and casts %s; the scroll crumbles.", pc.Name, req.Spell)
		if r.MagicSensed != nil {
			r.Reason += " " + sensedText(*r.MagicSensed)
		}
		if r.Aid != nil {
			r.Reason += fmt.Sprintf(" Hit Point maximum %d to %d, current %d to %d, for 8 hours.", pc.MaxHP, r.Aid.MaxAfter, r.Aid.HPBefore, r.Aid.HPAfter)
		}
		if r.Light != nil {
			r.Reason += fmt.Sprintf(" Light shines from %s for one hour.", r.Light.Item)
		}
	case srd521.ScrollDisintegrate:
		r.Reason = fmt.Sprintf("%s fails to read the Spell Scroll of %s; it disintegrates with no effect.", pc.Name, req.Spell)
	case srd521.ScrollSpellGone:
		r.Reason = fmt.Sprintf("%s fails to read the Spell Scroll of %s; the spell vanishes from it with no effect.", pc.Name, req.Spell)
	}
	return nil
}

// consumeScroll uses up one scroll of the prepared stack.
func consumeScroll(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, plan *game.ItemPlan) error {
	return consumeItem(ctx, tx, campaignID, actorID, plan.ItemID, plan.Quantity)
}

// consumeItem uses up one of an owned stack whose size the preparation read.
func consumeItem(ctx context.Context, tx pgx.Tx, campaignID, actorID, itemID uuid.UUID, quantity int) error {
	tag, err := tx.Exec(ctx, `UPDATE items SET quantity=quantity-1,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND quantity>0`, itemID, campaignID, actorID, quantity)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	return nil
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

// dawnText tells the owner what the passed dawns gave back.
func dawnText(recharges []srd521.ItemRecharge) string {
	text := ""
	for _, c := range recharges {
		text += fmt.Sprintf(" Dawn: the wand regains %d charges (%d to %d).", c.After-c.Before, c.Before, c.After)
	}
	return text
}

// rechargeAtDawn gives each owned Wand of Magic Detection in the campaign
// its 1d3 charges at every dawn from after before through after. Each dawn is
// a server event recorded on the wand, so a replay or a second rest over the
// same dawn never rolls again. A full wand rolls nothing.
func rechargeAtDawn(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, before, after int, dice srd521.Dice) ([]srd521.ItemRecharge, error) {
	events := srd521.DawnEvents(before, after)
	if len(events) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `SELECT id,properties FROM items WHERE campaign_id=$1 AND player_character_id IS NOT NULL AND quantity>0 AND (properties->>'srd521_id'=$2 OR properties->>'srd521_item'=$3) ORDER BY id FOR UPDATE`, campaignID, srd521.WandOfMagicDetectionID, srd521.EquipmentIdentityForSlug(srd521.WandOfMagicDetectionID))
	if err != nil {
		return nil, err
	}
	type wand struct {
		id    uuid.UUID
		props []byte
	}
	var wands []wand
	for rows.Next() {
		var w wand
		if err := rows.Scan(&w.id, &w.props); err != nil {
			rows.Close()
			return nil, err
		}
		wands = append(wands, w)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []srd521.ItemRecharge
	for _, w := range wands {
		record, ok := srd521.DecodeItemRecord(w.id.String(), w.props, true, false)
		if !ok {
			continue
		}
		changed := false
		for _, event := range events {
			if record.Charges == nil || *record.Charges >= srd521.WandMaxCharges {
				break
			}
			recharge, err := srd521.RechargeWand(record.ItemFacts, srd521.WandRechargeEvent{ID: event, Kind: srd521.RechargeDawn, Authoritative: true, PlaneHasDawn: true}, dice)
			if err != nil {
				continue
			}
			after := recharge.After
			record.Charges, record.Recharged, changed = &after, srd521.RecordRecharge(record.Recharged, event), true
			out = append(out, srd521.ItemRecharge{ItemID: w.id.String(), WandRecharge: *recharge})
		}
		if changed {
			encoded, err := json.Marshal(map[string]any{srd521.ItemChargesKey: *record.Charges, srd521.ItemRechargedKey: record.Recharged})
			if err != nil {
				return nil, err
			}
			if _, err := tx.Exec(ctx, `UPDATE items SET properties=properties||$1::jsonb,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, encoded, w.id, campaignID); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}
