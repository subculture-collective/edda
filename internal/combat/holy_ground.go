package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The ground of a Forbiddance or a Hallow stands in the fight like a barrier, once the
// storyteller has said who is on it. From then on the fight follows every step that
// takes a creature in or out.

// ground reports the ground of a Forbiddance or a Hallow.
func (b Barrier) ground() bool { return srd521.IsGroundSpell(b.Spell) }

// cross takes a creature to the other side of the barrier. The ground remembers who came
// in.
func (b *Barrier) cross(id uuid.UUID, inside bool) {
	if b.ground() && inside && !b.has(id) {
		b.Entered = append(slices.Clone(b.Entered), id)
	}
	b.put(id, inside)
}

// placeGround works out where the middle of the ground is: the point nearest to the
// player from which exactly those inside are in reach. It is nil when there is none on
// the line, and then nobody in the fight enters or leaves until the storyteller says so.
func (e *Encounter) placeGround(b *Barrier) {
	b.Middle = nil
	inside, far := map[int][]bool{0: {b.has(e.player().ID)}}, 0
	for _, foe := range e.Foes() {
		if d := e.GroundTo(foe.ID); d >= 0 && e.Living(foe.ID) {
			inside[d], far = append(inside[d], b.has(foe.ID)), max(far, d)
		}
	}
	fits := func(middle int) bool {
		for d, all := range inside {
			if slices.Contains(all, !b.reaches(d-middle)) {
				return false
			}
		}
		return true
	}
	for off := 0; off <= far+2*b.Reach+srd521.GroundStep; off += srd521.GroundStep {
		for _, middle := range []int{off, -off} {
			if fits(middle) {
				b.Middle = &middle
				return
			}
		}
	}
}

// PutGround puts the ground of a spell around the creatures that the storyteller says are
// on it. free are the ones that said the password. A creature that was not on it before,
// though the fight knew the ground, has come in.
func (e *Encounter) PutGround(b Barrier, inside, free []uuid.UUID) {
	i := slices.IndexFunc(e.Barriers, func(old Barrier) bool { return old.CastID == b.CastID })
	if i < 0 {
		i, e.Barriers = len(e.Barriers), append(slices.Clone(e.Barriers), b)
		e.Barriers[i].Inside = slices.Clone(inside)
	} else {
		e.Barriers = slices.Clone(e.Barriers)
	}
	one := &e.Barriers[i]
	for _, id := range inside {
		one.cross(id, true)
	}
	one.Inside, one.Free = slices.Clone(inside), slices.Clone(free)
	e.placeGround(one)
}

// HasGround reports the ground of a cast that the fight knows.
func (e *Encounter) HasGround(cast uuid.UUID) bool {
	return slices.ContainsFunc(e.Barriers, func(b Barrier) bool { return b.ground() && b.CastID == cast })
}

// Grounds are the ones that the fight knows.
func (e *Encounter) Grounds() []Barrier {
	return slices.DeleteFunc(slices.Clone(e.Barriers), func(b Barrier) bool { return !b.ground() })
}

// Hurts reports a creature on the ground of a Forbiddance that harms it.
func (b Barrier) Hurts(id uuid.UUID) bool {
	return b.Spell == srd521.ForbiddanceSpell && b.has(id) && slices.Contains(b.Affects, id) && !slices.Contains(b.Free, id)
}

// TakeEntered returns who came onto the ground of a cast since it was last asked.
func (e *Encounter) TakeEntered(cast uuid.UUID) []uuid.UUID {
	i := slices.IndexFunc(e.Barriers, func(b Barrier) bool { return b.CastID == cast })
	if i < 0 || len(e.Barriers[i].Entered) == 0 {
		return nil
	}
	out := e.Barriers[i].Entered
	e.Barriers = slices.Clone(e.Barriers)
	e.Barriers[i].Entered = nil
	return out
}

// StruckEntering marks that a creature took the damage for entering the ground of a cast
// on this turn. It reports whether the creature had taken it already.
func (e *Encounter) StruckEntering(cast, id uuid.UUID) bool {
	i := slices.IndexFunc(e.Barriers, func(b Barrier) bool { return b.CastID == cast })
	if i < 0 || e.Barriers[i].Struck[id] == e.TurnKey() {
		return true
	}
	struck := map[uuid.UUID]string{id: e.TurnKey()}
	for other, turn := range e.Barriers[i].Struck {
		if turn == e.TurnKey() {
			struck[other] = turn
		}
	}
	e.Barriers = slices.Clone(e.Barriers)
	e.Barriers[i].Struck = struck
	return false
}

// HallowOn is the Hallow whose extra effect works on a creature on its ground, or nil.
func (e *Encounter) HallowOn(id uuid.UUID, effect string) *Barrier {
	if e == nil || e.Quelled(id) {
		return nil
	}
	for i, b := range e.Barriers {
		light := effect == srd521.HallowDarkness || effect == srd521.HallowDaylight
		if b.Spell == srd521.HallowSpell && b.Effect == effect && b.has(id) && (light || slices.Contains(b.Affects, id)) {
			return &e.Barriers[i]
		}
	}
	return nil
}

// HallowAgainst reports a Hallow that keeps source from charming, frightening or
// possessing target, who is on its ground.
func (e *Encounter) HallowAgainst(source, target uuid.UUID) bool {
	return e != nil && !e.Quelled(source) && !e.Quelled(target) && slices.ContainsFunc(e.Barriers, func(b Barrier) bool {
		return b.Spell == srd521.HallowSpell && slices.Contains(b.Stops, source) && b.has(target)
	})
}

// closed says why the player can't teleport to feet from each creature: a Forbiddance
// lets nobody teleport in, and a Hallow can let creatures neither in nor out.
func (e *Encounter) closed(feet map[uuid.UUID]int) error {
	player := e.player().ID
	_, way := e.farthest(feet)
	for _, b := range e.Barriers {
		if !b.ground() || b.Middle == nil {
			continue
		}
		was, is := b.has(player), b.reaches(*b.Middle+way)
		switch {
		case b.Spell == srd521.ForbiddanceSpell && !was && is:
			return fmt.Errorf("The Forbiddance lets nobody teleport into its area.")
		case b.Effect == srd521.HallowInterference && slices.Contains(b.Affects, player) && was != is:
			return fmt.Errorf("The Hallow lets you teleport neither in nor out.")
		}
	}
	return nil
}
