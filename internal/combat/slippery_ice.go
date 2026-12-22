package combat

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// SlipperyIce is known occupancy for the ordinary two-actor walking fixture.
// The owner explicitly adjudicates every subsequent step, including the step
// that leaves the ice; distance to a foe is never treated as a map coordinate.
type SlipperyIce struct {
	Actor     uuid.UUID            `json:"actor_id"`
	Location  uuid.UUID            `json:"location_id"`
	Occupied  bool                 `json:"occupied"`
	LastEntry *srd521.TurnIdentity `json:"last_entry,omitempty"`
	LastStart *srd521.TurnIdentity `json:"last_start,omitempty"`
}

func (e *Encounter) IceTracked() bool { return e != nil && e.Ice != nil }

func (e *Encounter) IceStep(actor, location uuid.UUID, transition, kind string) error {
	if location == uuid.Nil || (kind != EncounterMove && kind != EncounterApproach && kind != EncounterRetreat) {
		return fmt.Errorf("Choose the actual next known movement action.")
	}
	if e == nil || e.Status != "active" || !e.Active().Player || e.Active().ID != actor || e.Active().HP <= 0 || e.Multi() || e.Mount != nil || e.Active().WalkBeforeFlight != 0 || e.dragging() || e.Active().Has(srd521.ConditionGrappled) {
		return fmt.Errorf("Slippery ice requires the known ordinary ground step without a mount, flight or dragged creature.")
	}
	if e.Ice != nil && (e.Ice.Actor != actor || e.Ice.Location != location) {
		return fmt.Errorf("Refresh the known slippery ice scene.")
	}
	occupied := e.Ice != nil && e.Ice.Occupied
	switch transition {
	case "enter":
		if occupied {
			return fmt.Errorf("Already on the ice: rule whether the step stays on it or leaves.")
		}
	case "stay", "leave":
		if !occupied {
			return fmt.Errorf("No confirmed ice occupancy.")
		}
	case "outside":
		if e.Ice == nil || occupied {
			return fmt.Errorf("Rule whether the step enters or leaves the ice.")
		}
	default:
		return fmt.Errorf("Rule whether the next step is on ice.")
	}
	e.iceStep = transition
	e.iceStepKind = kind
	e.iceStepActor = actor
	e.iceStepLocation = location
	e.iceStepFromMoved = e.Budget.Moved
	return nil
}

func (e *Encounter) IceDifficult(actor uuid.UUID) bool {
	return e.Ice != nil && e.Ice.Actor == actor && e.Ice.Occupied || e.iceStep == "enter" && e.iceStepActor == actor
}

// IceEntryDue is read-only and previews the exact first-entry trigger.
func (e *Encounter) IceEntryDue(transition string) bool {
	return transition == "enter" && (e.Ice == nil || e.Ice.LastEntry == nil || *e.Ice.LastEntry != e.TurnIdentity())
}

// CompleteIceStep settles a confirmed and already paid step. The engine rolls
// the save, if due, in its same transaction. No write occurs at preview.
func (e *Encounter) CompleteIceStep(actor, location uuid.UUID) (bool, error) {
	if e.iceStep == "" || e.iceStepActor != actor || e.iceStepLocation != location || e.Budget.Moved != e.iceStepFromMoved+5 {
		return false, fmt.Errorf("No actual ice step.")
	}
	next := SlipperyIce{Actor: actor, Location: location}
	if e.Ice != nil {
		next = *e.Ice
	}
	next.Occupied = e.iceStep == "enter" || e.iceStep == "stay"
	turn := e.TurnIdentity()
	due := e.IceEntryDue(e.iceStep)
	if due {
		next.LastEntry = &turn
	}
	e.Ice = &next
	e.iceStep = ""
	e.iceStepKind = ""
	return due, nil
}

// IceStart marks an actual own turn start, independently of the first entry.
func (e *Encounter) IceStart() bool {
	if e.Ice == nil || !e.Ice.Occupied || e.Status != "active" || !e.Active().Player || e.Active().ID != e.Ice.Actor || !e.TurnIdentity().Valid() {
		return false
	}
	turn := e.TurnIdentity()
	if e.Ice.LastStart != nil && *e.Ice.LastStart == turn {
		return false
	}
	next := *e.Ice
	next.LastStart = &turn
	e.Ice = &next
	return true
}
