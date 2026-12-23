package engine

import (
	"fmt"
	"regexp"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// failedScroll reports a cast whose Spell Scroll failed its reading check, so no
// spell was cast.
func failedScroll(receipt any) bool {
	r, ok := receipt.(*srd521.CohortCastReceipt)
	return ok && r != nil && r.Scroll != nil && !r.Scroll.Cast
}

// componentConsumed is the note a result carries when the cast used up a costly
// component.
var componentConsumed = regexp.MustCompile(`\. (One diamond|One flask of Holy Water|Diamond dust|Ruby dust|Mushroom powder|2 Copper Pieces) consumed`)

// noteItemCast tells the receipt how a scroll's reading went, and drops the
// component the item's casting did not need.
func noteItemCast(plan *game.CohortPlan, r *srd521.CohortCastReceipt) {
	if plan.Item == nil {
		return
	}
	if r.Scroll != nil && r.Scroll.Check != nil {
		r.Reason += fmt.Sprintf(" %s check %d vs DC %d succeeds.", srd521.AbilityLabel(r.Scroll.Check.Ability), r.Scroll.Check.Total, r.Scroll.CheckDC)
	}
	for i := range r.Results {
		r.Results[i].Outcome = componentConsumed.ReplaceAllString(r.Results[i].Outcome, "")
	}
}
