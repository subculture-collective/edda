package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Blast pushes creature id up to feet straight away from the player, in 5-foot steps, and
// stops where a wall or a barrier blocks the way. It returns the feet moved. What gives the
// creature cover stands between the two of them, and not behind it. Shove does the same
// between the active player and the other creature of its turn.
func (e *Encounter) Blast(id uuid.UUID, feet int) int {
	a, space := e.actor(id), e.SpaceOf(id)
	if a == nil || a.Player || space == nil || space.Validate() != nil {
		return 0
	}
	now, moved := *space, 0
	for ; moved < feet; moved += 5 {
		before := now
		if e.penned(id, e.player().ID, EncounterRetreat, &now) != nil {
			break
		}
		if now.put(before.along()+5, before.Rise); e.step(id, id, before.along(), &now, true) != nil {
			now = before
			break
		}
	}
	if moved == 0 {
		return 0
	}
	now.EyebiteFlight = nil
	e.give(id, now)
	e.travel(id, moved)
	e.unseat(id)
	e.leave(id)
	e.drag(id)
	e.actor(id).Beside = uuid.Nil
	e.noteGhastStenchMove(id, true)
	e.EndGrapples()
	return moved
}

// Headwind reports a creature in the Line of a live Gust of Wind: it is ruled there, and
// the wind has not blown it past the end of the Line.
func (e *Encounter) Headwind(id uuid.UUID) bool {
	z := e.Zone
	if z == nil || !z.Rule().Headwind || !slices.Contains(z.Members, id) || e.Beyond(z) {
		return false
	}
	feet := e.GroundTo(id)
	return feet >= 0 && feet <= srd521.GustFeet
}
