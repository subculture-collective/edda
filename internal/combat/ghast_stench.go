package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// noteGhastStenchMove bounds the Ghast's pairwise adjudication. A linear
// player/focus movement knows only that pair's new exact distance. Moving an
// NPC never simulates its distance to other NPCs. Fresh GM Space replaces
// these flags through the existing revision, without changing other rules'
// handling of Near or distance.
func (e *Encounter) noteGhastStenchMove(mover uuid.UUID, focusDistanceKnown bool) {
	if !e.Multi() || !slices.ContainsFunc(e.Actors, func(a EncounterActor) bool {
		f := e.RosterOf(a.ID)
		return f != nil && f.Slug == srd521.FoeGhast
	}) {
		return
	}
	focus := e.FocusFoe().ID
	player := e.player().ID
	for _, a := range e.Actors {
		if a.Player || (mover != player && mover != a.ID) {
			continue
		}
		old := e.SpaceOf(a.ID)
		if old == nil {
			continue
		}
		space := *old
		if mover == a.ID {
			space.StenchNearStale = true
			space.StenchDistanceStale = space.StenchDistanceStale || !focusDistanceKnown
		} else if a.ID != focus || !focusDistanceKnown {
			space.StenchDistanceStale = true
		}
		e.SetFoeSpace(a.ID, space)
	}
}
