package combat

import "github.com/google/uuid"

// Shuts reports a creature that a Wish makes immune to a spell (srd521.SpellImmunity).
func (e *Encounter) Shuts(id uuid.UUID, spell string) bool {
	a := e.actor(id)
	return a != nil && a.Wards.Shuts(spell)
}

// SettleShut suppresses the conditions of the spells that creatures are immune to now, and
// lets those of the others work again. Their wards must be read.
func (e *Encounter) SettleShut() {
	for i := range e.Actors {
		if a := &e.Actors[i]; a.Wards.Shut != "" || a.AnyQuelled() {
			a.Conditions = a.Quell(a.Quelled, a.Wards)
		}
	}
}
