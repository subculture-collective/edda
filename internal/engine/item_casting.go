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
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if a := encounterActor(encounter, pc.ID); activeEncounter(encounter) && a != nil {
		conditions, err = a.Conditions, nil
	}
	if err != nil {
		return nil, ErrActionRefresh
	}
	req.Conditions = &conditions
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

// useSpellItem takes what a casting costs from its item, which its last charge
// can destroy.
func useSpellItem(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, item *game.ItemCast, dice srd521.Dice) (*srd521.SpellItemUse, error) {
	use, err := srd521.UseSpellItem(sheet, item.Record.ItemFacts, item.Casting, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	if use.Destroyed() {
		return use, destroyItem(ctx, tx, campaign, pc.ID, item.ID)
	}
	if use.Plain {
		return use, plainStaff(ctx, tx, campaign, pc.ID, item.ID)
	}
	keys := map[string]any{}
	if item.Casting.Charges > 0 {
		keys[srd521.ItemChargesKey] = use.After
	}
	if item.Casting.Daily {
		keys[srd521.ItemSpentKey] = use.Spent
	}
	if len(keys) == 0 {
		return use, nil
	}
	return use, setItemProperties(ctx, tx, campaign, pc.ID, item.ID, keys)
}

// plainStaff turns a staff that lost its magic into an ordinary Quarterstaff in
// the same hand.
func plainStaff(ctx context.Context, tx pgx.Tx, campaign, actor, item uuid.UUID) error {
	tag, err := tx.Exec(ctx, `UPDATE items SET name='Quarterstaff',description=NULL,rarity='common',properties='{"srd521_id":"quarterstaff"}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=1`, item, campaign, actor)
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
	if item != nil {
		srd521.BindWizardCasting(build, sheet)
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
	if err := srd521.RecallSpellSlot(build, sheet, r, dice); err != nil {
		return nil, "", false, err
	}
	return r, with, true, saveCaster(ctx, tx, campaign, pc.ID, build, pc.HP)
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
	r, ok := receipt.(*srd521.CohortCastReceipt)
	return ok && r != nil && r.Scroll != nil && !r.Scroll.Cast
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
