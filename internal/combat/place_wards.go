package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// DropLooseWards forgets a ward's hold on a creature whose condition something
// else has ended.
func (e *Encounter) DropLooseWards() {
	if e == nil {
		return
	}
	e.Afflictions = slices.DeleteFunc(e.Afflictions, func(a Affliction) bool {
		return srd521.IsWardInstance(a.InstanceID) && !e.wardHolds(a)
	})
}

func (e *Encounter) wardHolds(a Affliction) bool {
	i := slices.IndexFunc(e.Actors, func(actor EncounterActor) bool { return actor.ID == a.TargetID })
	return i >= 0 && slices.ContainsFunc(e.Actors[i].Instances, func(c srd521.ConditionInstance) bool { return c.ID == a.InstanceID })
}

// WardOn is the record of a ward's hold on a creature, or nil.
func (e *Encounter) WardOn(target uuid.UUID, instance string) *Affliction {
	if e == nil {
		return nil
	}
	for i := range e.Afflictions {
		if a := &e.Afflictions[i]; a.TargetID == target && a.InstanceID == instance {
			return a
		}
	}
	return nil
}
