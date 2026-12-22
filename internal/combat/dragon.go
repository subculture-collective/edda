package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const EncounterCommandDragon = "combat-command-dragon"

// DragonOrder is a single verbal command for the turn immediately after
// the caster's. Only the GM can supply reach and the complete cone.
type DragonOrder struct {
	Action    uuid.UUID      `json:"action_id"`
	Encounter uuid.UUID      `json:"encounter_id"`
	Cast      uuid.UUID      `json:"cast_id"`
	Caster    uuid.UUID      `json:"caster_id"`
	Round     int            `json:"round"`
	Target    uuid.UUID      `json:"target_id"`
	RendFeet  int            `json:"rend_feet"`
	Cone      []DragonVictim `json:"cone"`
}

type DragonVictim struct {
	ID   uuid.UUID `json:"id"`
	Feet int       `json:"feet"`
}

func (a EncounterActor) IsDragonSpirit() bool {
	return a.Ally && a.Foe != nil && a.Foe.Dragon != nil
}

func (e *Encounter) DragonSpirit() *EncounterActor {
	for i := range e.Actors {
		if e.Actors[i].IsDragonSpirit() {
			return &e.Actors[i]
		}
	}
	return nil
}

// JoinAlly inserts a summoned ally, the Draconic Spirit or a steed, right
// after the player on the player's Initiative, without a roll. The original
// focus must be parked when this changes a duel into a group.
func (e *Encounter) JoinAlly(a EncounterActor) {
	if !e.Multi() {
		e.Focus = e.Foes()[0].ID
		e.Target = e.Focus
	}
	i := slices.IndexFunc(e.Actors, func(p EncounterActor) bool { return p.Player })
	a.Initiative = e.Actors[i].Initiative
	e.Actors = slices.Insert(e.Actors, i+1, a)
}

// LeaveDragon removes just the spirit, keeping the current turn and focus.
func (e *Encounter) LeaveDragon() {
	if a := e.DragonSpirit(); a != nil {
		e.Leave(a.ID)
	}
}

// DragonPerceives resolves only the spirit's own view of a ruled target.
// Blindsight does not depend on the light. Total cover still blocks it.
func (s Space) DragonPerceives(hidden bool) (seen, resolved bool) {
	if s.Validate() != nil {
		return false, false
	}
	if s.Cover == "total" {
		return false, true
	}
	if *s.DistanceFeet <= srd521.DraconicSpiritBlindsight {
		return true, true
	}
	sight, err := s.Sight(&Senses{DarkvisionFeet: srd521.DraconicSpiritDarkvision})
	return sight.Seen && !hidden, err == nil
}
