package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// delayedVoidReason closes a pending event when the encounter's turns stop:
// no supported rule says when a target's next turn ends after that.
const delayedVoidReason = "The encounter ended before the target's next turn ended. Timing after an encounter is not supported, so no delayed damage is applied."

// ScheduleTargetTurnEnd saves one delayed event for the end of the target's
// next turn: later this round when it acts after the active actor, otherwise
// in the next round. A target outside the turn order has no known turn.
func (e *Encounter) ScheduleTargetTurnEnd(event srd521.DelayedDamage) (srd521.DelayedDamage, error) {
	target := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.ID.String() == event.TargetID })
	if e.Status != "active" || target < 0 || target == e.Turn || event.CastID == "" {
		return event, fmt.Errorf("the target's next turn is unknown")
	}
	event.Phase, event.Status, event.DueTurn, event.DueRound = srd521.DelayedTargetTurnEnd, srd521.DelayedPending, target, e.Round
	if target < e.Turn && !e.ActsAgain(e.Actors[target].ID) {
		event.DueRound++
	}
	e.Delayed = append(slices.Clone(e.Delayed), event)
	return event, nil
}

// markDue marks the events the turn now ending triggers. It copies before
// writing because previews advance a shallow copy of the encounter.
func (e *Encounter) markDue() {
	cloned := false
	for i, event := range e.Delayed {
		if event.Status == srd521.DelayedPending && event.Phase == srd521.DelayedTargetTurnEnd && event.DueRound == e.Round && event.DueTurn == e.Turn {
			if !cloned {
				e.Delayed, cloned = slices.Clone(e.Delayed), true
			}
			e.Delayed[i].Status = srd521.DelayedDue
		}
	}
}

// PendingAtTurnEnd lists the events the end of actor's next turn triggers.
func (e *Encounter) PendingAtTurnEnd(actor uuid.UUID) []srd521.DelayedDamage {
	var result []srd521.DelayedDamage
	for _, event := range e.Delayed {
		if event.Status == srd521.DelayedPending && event.TargetID == actor.String() {
			result = append(result, event)
		}
	}
	return result
}

// SettleDelayed resolves each due event once through resolve and, once the
// encounter is over, closes the pending ones. It returns the events it changed.
func (e *Encounter) SettleDelayed(resolve func(srd521.DelayedDamage) (srd521.DelayedDamage, error)) ([]srd521.DelayedDamage, error) {
	var changed []srd521.DelayedDamage
	for i := range e.Delayed {
		event := e.Delayed[i]
		switch {
		case event.Status == srd521.DelayedDue:
			var err error
			if event, err = resolve(event); err != nil {
				return nil, err
			}
		case event.Status == srd521.DelayedPending && e.Status != "active":
			event.Status, event.Reason = srd521.DelayedUnavailable, delayedVoidReason
		default:
			continue
		}
		e.Delayed = slices.Clone(e.Delayed)
		e.Delayed[i] = event
		changed = append(changed, event)
	}
	return changed, nil
}
