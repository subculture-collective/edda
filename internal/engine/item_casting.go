package engine

import (
	"context"
	"fmt"
	"regexp"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// mayRule refuses a ruling about a spell the character has no way to cast.
func mayRule(ctx context.Context, tx pgx.Tx, pc domain.PlayerCharacter, spell string) error {
	ok, err := game.CanCast(ctx, tx, pc, spell)
	if err == nil && !ok {
		err = ErrRulingNotFound
	}
	return err
}

// readCastScroll reads the scroll a spell is cast from: it makes the check the
// reading needs and uses the scroll up.
func readCastScroll(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, item *game.ItemCast, dice srd521.Dice) (*srd521.ScrollReceipt, error) {
	req := *item.Scroll
	conditions, err := conditionsNow(pc, encounter)
	if err != nil {
		return nil, ErrActionRefresh
	}
	req.Conditions, req.Reader = conditions, pc.ID.String()
	scroll, err := srd521.UseScroll(sheet, req, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if scroll.Consumed {
		if err := consumeItem(ctx, tx, campaign, pc.ID, item.ID, item.Quantity); err != nil {
			return nil, err
		}
	}
	return scroll, nil
}

// readItemCasting pays for Bless and Light, which have castings of their own, when an item
// or a Wish casts them: it reads the scroll, takes the item's charges or spends what the
// caster's own Wish costs. It says what the receipt adds about that.
func readItemCasting(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, sheet *srd521.CharacterSheet, encounter *combat.Encounter, item *game.ItemCast, dice srd521.Dice) (*srd521.ScrollReceipt, string, error) {
	switch {
	case item.Own():
		lock, err := srd521.LockIntervention(build, item.Casting, dice)
		if err != nil || srd521.PayWish(build, sheet, item.Casting) != nil {
			return nil, "", ErrActionRefresh
		}
		return nil, lock.Note(), nil
	case item.Charged():
		use, err := useSpellItem(ctx, tx, campaign, pc, sheet, encounter, item, dice)
		if err != nil {
			return nil, "", err
		}
		return nil, use.Line(), nil
	}
	scroll, err := readCastScroll(ctx, tx, campaign, pc, sheet, encounter, item, dice)
	return scroll, scrollChecked(scroll), err
}

// useSpellItem takes what a casting costs from its item, which its last charge
// can destroy.
func useSpellItem(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, item *game.ItemCast, dice srd521.Dice) (*srd521.SpellItemUse, error) {
	use, err := srd521.UseSpellItem(sheet, item.Record.ItemFacts, item.Casting, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if item.Casting.Harms > 0 {
		return use, nil // readsWrong tells and does the rest.
	}
	if use.Dose() {
		return use, consumeSome(ctx, tx, campaign, pc.ID, item.ID, item.Quantity, max(1, item.Vials))
	}
	wonder := item.Casting.Spell == srd521.WandOfWonderID // What its last charge does comes first.
	if use.Destroyed() && !wonder {
		return use, destroyItem(ctx, tx, campaign, pc.ID, item.ID)
	}
	if use.Plain {
		return use, plainItem(ctx, tx, campaign, pc.ID, item)
	}
	if dc := item.Casting.CheckDC; dc > 0 {
		conditions, err := conditionsNow(pc, encounter)
		if err != nil {
			return nil, ErrActionRefresh
		}
		check := srd521.Check{Kind: srd521.AbilityCheck, Ability: "intelligence", Skill: "arcana", Conditions: conditions, Tester: pc.ID.String()}
		_, check.Advantage = sheet.ItemAdvantage(item.Record.ID)
		checked, err := srd521.ResolveCheck(sheet, check, srd521.Difficulty{Value: dc, PlayerKnown: true, OutcomeKnown: true}, dice)
		if err != nil {
			return nil, err
		}
		receipt := checked.PlayerReceipt()
		use.Check, use.CheckDC, use.Failed = &receipt, dc, !checked.Success()
	}
	keys := map[string]any{}
	if wonder || item.Casting.Pending != nil {
		keys[srd521.ItemPendingKey] = nil
	}
	if item.Casting.Pulled {
		if use.Wild = use.Failed; !use.Failed {
			keys[srd521.ItemStrainKey] = true
		}
	}
	if item.Casting.Gaze > 0 {
		if err := bendsOrb(ctx, tx, campaign, pc, encounter, item, use, dice); err != nil {
			return nil, err
		}
		if use.Control != "" {
			keys[srd521.ItemControlKey] = use.Control
		}
	}
	if use.RestHours > 0 {
		now, err := game.ReadSpellClock(ctx, tx, campaign)
		if err != nil {
			return nil, err
		}
		keys[srd521.ItemReadyKey] = now + use.RestHours*3600
		if item.Record.ID == srd521.WellOfManyWorldsID {
			keys[srd521.ItemOpenKey] = true
		}
	}
	if use.Part != "" {
		keys[srd521.ItemPartsKey] = use.Parts
	}
	if item.Casting.Charges > 0 {
		keys[srd521.ItemChargesKey] = use.After
	}
	if len(use.Spent) > len(item.Record.Spent) {
		keys[srd521.ItemSpentKey] = use.Spent
	}
	if use.Size > 0 {
		keys[srd521.ItemStoredKey] = use.Left
	}
	if item.Record.ID == srd521.GemOfBrightnessID {
		keys[srd521.ItemLitKey] = false // Another of its functions ends its light.
	}
	if len(keys) == 0 {
		return use, nil
	}
	return use, setItemProperties(ctx, tx, campaign, pc.ID, item.ID, keys)
}

// plainItem turns an item that lost its magic into an ordinary object: a staff into a
// Quarterstaff in the same hand, and a Ring of Three Wishes into a ring that matters only
// to the story.
func plainItem(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, item *game.ItemCast) error {
	name, kind, description, properties := "Quarterstaff", domain.ItemTypeWeapon, (*string)(nil), `{"srd521_id":"quarterstaff"}`
	if item.Record.ID == srd521.RingOfThreeWishesID {
		spent := "An ordinary ring. It granted its last wish, and its magic is gone."
		name, kind, description, properties = "Ring", domain.ItemTypeQuest, &spent, `{"`+game.StoryItemKey+`":true}`
	}
	if item.Record.ID == srd521.GemOfBrightnessID {
		spent := "A jewel worth 50 GP. It was a Gem of Brightness, and its magic is gone."
		name, kind, description, properties = "Jewel", domain.ItemTypeQuest, &spent, `{"`+game.StoryItemKey+`":true}`
	}
	tag, err := tx.Exec(ctx, `UPDATE items SET name=$4,item_type=$5,description=$6,rarity='common',equipped=equipped AND $5='weapon',properties=$7,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1`, item.ID, campaign, actor, name, string(kind), description, properties)
	if err == nil && tag.RowsAffected() != 1 {
		err = ErrActionRefresh
	}
	return err
}

// castReaction casts a Reaction spell in its window: with the spell slot the
// request names, or from the scroll the preparation read. A scroll whose reading
// check failed is used up and casts nothing; cast is then false. It returns the
// save DC of the spell and what it was cast with.
func castReaction(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, item *game.ItemCast, entry string, now int, dice srd521.Dice) (r *srd521.CohortCastReceipt, with string, cast bool, err error) {
	build, err := bardBuild(pc)
	if err != nil {
		return nil, "", false, err
	}
	slot := request.Intent.SlotLevel
	with = fmt.Sprintf("level %d slot", slot)
	var scroll *srd521.ScrollReceipt
	srd521.BindClassCasting(build, sheet, entry)
	var charges *srd521.SpellItemUse
	switch {
	case item.Charged():
		if charges, err = useSpellItem(ctx, tx, campaign, pc, sheet, encounter, item, dice); err != nil {
			return nil, "", false, err
		}
		with = item.Casting.Paid()
		srd521.BindItemCasting(build, sheet, entry, item.Casting)
	case item != nil:
		if scroll, err = readCastScroll(ctx, tx, campaign, pc, sheet, encounter, item, dice); err != nil {
			return nil, "", false, err
		}
		with = fmt.Sprintf("level %d %s", slot, srd521.SpellScrollItem)
		if !scroll.Cast {
			return srd521.FailedScrollCast(build, sheet, entry, scroll, now), with, false, nil
		}
		srd521.BindItemCasting(build, sheet, entry, item.Casting)
	}
	srd521.InitiateCastSheet(sheet, build, entry)
	if r, err = srd521.BeginCohortCast(build, sheet, entry, slot, request.ActionID.String(), now); err != nil {
		return nil, "", false, ErrActionRefresh
	}
	if scroll != nil {
		r.Scroll = scroll
		r.SourceIDs = append(r.SourceIDs, scroll.SourceIDs...)
	}
	r.Charges = charges
	if err := srd521.RecallSpellSlot(build, sheet, r, dice); err != nil {
		return nil, "", false, err
	}
	if err := saveCaster(ctx, tx, campaign, pc.ID, build, pc.HP); err != nil {
		return nil, "", false, err
	}
	spell, _ := srd521.CohortSpellByID(r.Spell)
	cost, said, err := strain(ctx, tx, campaign, pc, encounter, request.ActionID, []int{max(slot, spell.Level)}, dice)
	if err == nil && cost != nil {
		r.StressDamage = cost
		r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: wishStress, Outcome: said})
	}
	return r, with, true, err
}

// reactionNote is what a Reaction spell says besides its effect: the check of the scroll it
// was read from, and what the stress of Wish cost its caster.
func reactionNote(r *srd521.CohortCastReceipt) string {
	note := scrollChecked(r.Scroll)
	if r.Charges != nil {
		note += r.Charges.Line()
	}
	for _, result := range r.Results {
		if result.Target == wishStress {
			note += " " + result.Target + " " + result.Outcome
		}
	}
	return note
}

// paidWith is what a Reaction spell was cast with, in its receipt: one slot or scroll, or an
// item's charges.
func paidWith(r *srd521.CohortCastReceipt, with string) string {
	if r.Charges != nil {
		return with
	}
	return "one " + with
}

// scrollChecked is what a receipt says about the check a reading passed, or "".
func scrollChecked(scroll *srd521.ScrollReceipt) string {
	if scroll == nil || scroll.Check == nil {
		return ""
	}
	return fmt.Sprintf(" %s check %d vs DC %d succeeds.", srd521.AbilityLabel(scroll.Check.Ability), scroll.Check.Total, scroll.CheckDC)
}

// failedScroll reports a cast whose Spell Scroll failed its reading check, so no
// spell was cast.
func failedScroll(receipt any) bool {
	var scroll *srd521.ScrollReceipt
	switch r := receipt.(type) {
	case *srd521.CohortCastReceipt:
		if r != nil {
			if scroll = r.Scroll; r.Charges != nil && r.Charges.Torn() {
				return true
			}
		}
	case *srd521.LightReceipt:
		if r != nil {
			scroll = r.Scroll
		}
	}
	return scroll != nil && !scroll.Cast
}

// componentConsumed is the note a result carries when the cast used up a costly
// component.
var componentConsumed = regexp.MustCompile(`\. (?:(?:One diamond|One flask of Holy Water|Diamond dust|Ruby dust|Mushroom powder|2 Copper Pieces) consumed|(?:Ink|Jade dust) is consumed|(?:The focus|The valued jade dust) is retained)`)

// noteItemCast tells the receipt how a scroll's reading went or what the item's
// charges did, and drops the
// component the item's casting did not need.
func noteItemCast(plan *game.CohortPlan, r *srd521.CohortCastReceipt) {
	if plan.Item == nil {
		return
	}
	r.Reason += scrollChecked(r.Scroll)
	if r.Charges != nil {
		r.Reason += r.Charges.Line()
	}
	if note := plan.Item.Casting.Note; note != "" {
		r.Reason += " " + note
	}
	for i := range r.Results {
		r.Results[i].Outcome = componentConsumed.ReplaceAllString(r.Results[i].Outcome, "")
	}
}

// conditionsNow are the conditions of a character: in a fight those of its actor.
func conditionsNow(pc domain.PlayerCharacter, encounter *combat.Encounter) (*srd521.Conditions, error) {
	if a := encounterActor(encounter, pc.ID); activeEncounter(encounter) && a != nil {
		return &a.Conditions, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	return &conditions, err
}
