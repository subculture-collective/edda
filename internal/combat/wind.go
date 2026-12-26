package combat

import (
	"cmp"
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

// windBars reports that creature mover can't go from the side of a on which it is to b, or
// the other way, because a Wind Wall between them stops it.
func (e *Encounter) windBars(mover, a, b uuid.UUID) bool {
	return slices.Contains(e.Walled, a) != slices.Contains(e.Walled, b) && e.windStops(e.actor(mover))
}

// windStops reports a creature that can't pass through a Wind Wall: one in gaseous form, and
// a flying one that is Small or smaller. A creature that can fly counts as flying.
func (e *Encounter) windStops(a *EncounterActor) bool {
	switch {
	case a == nil:
		return false
	case a.Wards.Mist != "" || a.Wards.Cloud != "":
		return true
	case !e.flies(a):
		return false
	case a.Player:
		return e.SmallCaster
	}
	var m srd521.Monster
	var err error
	if block := e.RosterOf(a.ID); block != nil {
		m, err = block.Record()
	} else {
		m, err = a.Foe.Summon.Record()
	}
	size := cmp.Or(m.SwarmOf, a.Size, srd521.LargestSize(m.Sizes))
	return err == nil && srd521.Slight(e.SizeNow(a.ID, size))
}

var windWallLabel = func() string { s, _ := srd521.CohortSpellByID(srd521.WindWallSpell); return s.Label }()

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
