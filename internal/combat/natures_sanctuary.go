package combat

import (
	"slices"

	"github.com/google/uuid"
)

// Sanctuary is the Druid's live Nature's Sanctuary. Inside holds only the
// Druid and its allies: who else stands in the Cube is never recorded here.
type Sanctuary struct {
	CasterID uuid.UUID `json:"caster_id"`
	// PointID names the ruled point the Cube stands on.
	PointID    uuid.UUID   `json:"point_id"`
	Resistance string      `json:"resistance"`
	EndsRound  int         `json:"ends_round"`
	Inside     []uuid.UUID `json:"inside,omitempty"`
}

// LiveSanctuary is the Cube that still stands: its minute is not over and the
// Druid is neither Incapacitated nor at 0 Hit Points.
func (e *Encounter) LiveSanctuary() *Sanctuary {
	if e == nil || e.Status != "active" || e.Sanctuary == nil {
		return nil
	}
	s := e.Sanctuary
	index := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.Player && a.ID == s.CasterID })
	if index < 0 || e.Actors[index].HP <= 0 || e.Actors[index].IsIncapacitated() {
		return nil
	}
	if e.Round > s.EndsRound || e.Round == s.EndsRound && e.Turn >= index {
		return nil
	}
	return s
}

// InSanctuary reports the Druid or an ally standing in the live Cube.
func (e *Encounter) InSanctuary(id uuid.UUID) bool {
	s := e.LiveSanctuary()
	return s != nil && slices.Contains(s.Inside, id)
}

// SanctuaryResistance is the damage type the Cube makes this ally resist, or
// "". The Druid already has it from Nature's Ward.
func (e *Encounter) SanctuaryResistance(id uuid.UUID) string {
	if a := e.actorIn(id); a == nil || !a.Ally || !e.InSanctuary(id) {
		return ""
	}
	return e.Sanctuary.Resistance
}

// SanctuaryMembers keeps of the ruled occupants the Druid and its allies.
func (e *Encounter) SanctuaryMembers(caster uuid.UUID, occupants []uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for _, a := range e.Actors {
		if (a.ID == caster || a.Ally) && slices.Contains(occupants, a.ID) {
			out = append(out, a.ID)
		}
	}
	return out
}

func (e *Encounter) actorIn(id uuid.UUID) *EncounterActor {
	if e == nil {
		return nil
	}
	return e.actor(id)
}
