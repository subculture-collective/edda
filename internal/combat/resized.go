package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// ResizedBy is the live Enlarge or Reduce on the creature, or "".
func (e *Encounter) ResizedBy(id uuid.UUID) string {
	if e == nil {
		return ""
	}
	if i := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.ID == id }); i >= 0 {
		return e.Actors[i].Resized
	}
	return ""
}

// SizeNow is the creature's own size as a live Enlarge or Reduce makes it.
func (e *Encounter) SizeNow(id uuid.UUID, size string) string {
	return srd521.Resize(size, e.ResizedBy(id))
}

// Strengthened reports a creature whose Strength checks and saving throws have Advantage
// from Enlarge, and Weakened one whose have Disadvantage from Reduce.
func (e *Encounter) Strengthened(id uuid.UUID, ability string) bool {
	return ability == "strength" && e.ResizedBy(id) == srd521.EnlargeChoice
}

func (e *Encounter) Weakened(id uuid.UUID, ability string) bool {
	return ability == "strength" && e.ResizedBy(id) == srd521.ReduceChoice
}
