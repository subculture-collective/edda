package combat

import "github.com/google/uuid"

// DodgingOnDexSave uses the current Speed/condition owner; Dodge is lost
// when the creature becomes Incapacitated or its Speed reaches zero.
func (e *Encounter) DodgingOnDexSave(id uuid.UUID) bool {
	a := e.actor(id)
	return a != nil && a.Dodging && !a.IsIncapacitated() && actorSpeed(*a) > 0
}
