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

// WardOn is the record of a ward's hold on a creature, or nil. instance names the hold
// (srd521.WardInstanceID), whether or not it gives a condition.
func (e *Encounter) WardOn(target uuid.UUID, instance string) *Affliction {
	if e == nil {
		return nil
	}
	for i := range e.Afflictions {
		if a := &e.Afflictions[i]; a.TargetID == target && a.CastID == srd521.WardCastID(instance) {
			return a
		}
	}
	return nil
}

// WardGrips reports a creature that a ward still holds, by a record of its own or by what
// a stored spell does on the creature's turns.
func (e *Encounter) WardGrips(target uuid.UUID, instance string) bool {
	return e.WardOn(target, instance) != nil || e != nil && slices.ContainsFunc(e.TurnEffects, func(t TurnEffect) bool {
		return t.TargetID == target && t.ID == srd521.WardCastID(instance)
	})
}
