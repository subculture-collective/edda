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

// noteItemCast tells the receipt how a scroll's reading went, and drops the
// component the item's casting did not need.
func noteItemCast(plan *game.CohortPlan, r *srd521.CohortCastReceipt) {
	if plan.Item == nil {
		return
	}
	r.Reason += scrollChecked(r.Scroll)
	for i := range r.Results {
		r.Results[i].Outcome = componentConsumed.ReplaceAllString(r.Results[i].Outcome, "")
	}
}
