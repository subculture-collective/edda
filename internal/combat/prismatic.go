package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// VioletRay is private. The GM's destination never appears in the player view.
type VioletRay struct {
	Instance    srd521.ConditionInstance `json:"instance"`
	Caster      uuid.UUID                `json:"caster"`
	Target      uuid.UUID                `json:"target"`
	DC          int                      `json:"dc"`
	Origin      uuid.UUID                `json:"origin"`
	Destination uuid.UUID                `json:"destination"`
}

// DepartPlane removes the traveling creature from initiative without
// treating the departure as a killing blow or changing its saved HP.
func (e *Encounter) DepartPlane(id uuid.UUID) {
	i := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.ID == id && !a.Player })
	if i < 0 {
		return
	}
	if e.FocusFoe().ID == id {
		for _, a := range e.Actors {
			if a.ID != id && !a.Player && !a.Ally && a.HP > 0 {
				_ = e.Aim(a.ID)
				break
			}
		}
	}
	if e.Target == id {
		e.Target = uuid.Nil
	}
	if i < e.Turn {
		e.Turn--
	}
	e.Actors = slices.Delete(e.Actors, i, i+1)
	e.Afflictions = slices.DeleteFunc(e.Afflictions, func(a Affliction) bool { return a.TargetID == id })
	e.TurnEffects = slices.DeleteFunc(e.TurnEffects, func(t TurnEffect) bool { return t.TargetID == id })
	if !e.Multi() {
		e.Focus, e.Target = uuid.Nil, uuid.Nil
	}
	if e.Defeated() {
		e.Status = "completed"
	}
	e.EndGrapples()
}
